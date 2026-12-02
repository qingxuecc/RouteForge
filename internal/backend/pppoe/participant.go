package pppoe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/filetxn"
	backendnmcli "routeforge/internal/backend/nmcli"
	"routeforge/internal/domain"
	"routeforge/internal/security"
)

const participantName = "pppoe"
const connectionPrefix = "routeforge:pppoe:"

type DesiredUplink struct {
	Uplink       domain.Uplink
	Password     string
	ParentIfName string
}

type snapshotEntry struct {
	ID      string                 `json:"id"`
	Path    string                 `json:"path"`
	Content domain.EncryptedSecret `json:"content"`
	Active  bool                   `json:"active"`
}

type participantSnapshot struct {
	Profiles []snapshotEntry `json:"profiles"`
}

type Participant struct {
	runner      command.Runner
	secrets     *security.SecretStore
	connections string
	desired     []DesiredUplink
}

func NewParticipant(runner command.Runner, secrets *security.SecretStore, connections string, desired []DesiredUplink) *Participant {
	return &Participant{runner: runner, secrets: secrets, connections: filepath.Clean(connections), desired: append([]DesiredUplink(nil), desired...)}
}

func (p *Participant) Name() string { return participantName }

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	connections, err := backendnmcli.ListConnectionFiles(ctx, p.runner)
	if err != nil {
		return nil, err
	}
	active, err := p.list(ctx, true)
	if err != nil {
		return nil, err
	}
	activeSet := make(map[string]bool, len(active))
	for _, id := range active {
		activeSet[id] = true
	}
	snapshot := participantSnapshot{Profiles: []snapshotEntry{}}
	for _, connection := range connections {
		if !strings.HasPrefix(connection.ID, connectionPrefix) {
			continue
		}
		path := filepath.Clean(strings.TrimSpace(connection.Path))
		if !within(p.connections, path) {
			return nil, fmt.Errorf("PPPoE profile %s has unsafe path %q", connection.ID, path)
		}
		file, err := filetxn.Capture(path)
		if err != nil {
			return nil, err
		}
		if !file.Exists || file.Mode&0o077 != 0 {
			return nil, fmt.Errorf("PPPoE profile %s is absent or has unsafe permissions", connection.ID)
		}
		envelope, err := p.secrets.Seal("pppoe-snapshot:"+connection.ID, file.Content)
		if err != nil {
			return nil, err
		}
		snapshot.Profiles = append(snapshot.Profiles, snapshotEntry{ID: connection.ID, Path: path, Content: envelope, Active: activeSet[connection.ID]})
	}
	sort.Slice(snapshot.Profiles, func(i, j int) bool { return snapshot.Profiles[i].ID < snapshot.Profiles[j].ID })
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	current, err := p.list(ctx, false)
	if err != nil {
		return err
	}
	for _, id := range current {
		if strings.HasPrefix(id, connectionPrefix) {
			if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
				return err
			}
		}
	}
	for _, desired := range p.desired {
		for _, profile := range renderKeyfiles(desired) {
			path := filepath.Join(p.connections, profile.filename)
			if err := filetxn.Install(path, profile.content, 0o600); err != nil {
				return err
			}
		}
	}
	if _, err := p.runner.Run(ctx, "nmcli", "connection", "reload"); err != nil {
		return err
	}
	for _, desired := range p.desired {
		if _, err := p.runner.Run(ctx, "nmcli", "connection", "up", "id", connectionPrefix+desired.Uplink.ID); err != nil {
			return fmt.Errorf("activate PPPoE uplink %s: %w", desired.Uplink.ID, err)
		}
	}
	return nil
}

func (p *Participant) Health(ctx context.Context) error {
	for _, desired := range p.desired {
		output, err := p.runner.Run(ctx, "nmcli", "--escape", "no", "-g", "GENERAL.STATE,IP4.ADDRESS,IP4.GATEWAY", "connection", "show", "id", connectionPrefix+desired.Uplink.ID)
		if err != nil {
			return err
		}
		state := strings.ToLower(string(output))
		if !strings.Contains(state, "activated") || !strings.Contains(state, "/") {
			return fmt.Errorf("PPPoE uplink %s lacks an active session and IPv4 address", desired.Uplink.ID)
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot participantSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode PPPoE snapshot: %w", err)
	}
	current, err := p.list(ctx, false)
	if err != nil {
		return err
	}
	var restoreErrors []error
	for _, id := range current {
		if strings.HasPrefix(id, connectionPrefix) {
			_, deleteErr := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id)
			restoreErrors = append(restoreErrors, deleteErr)
		}
	}
	for _, entry := range snapshot.Profiles {
		if !strings.HasPrefix(entry.ID, connectionPrefix) || !within(p.connections, filepath.Clean(entry.Path)) {
			return fmt.Errorf("unsafe PPPoE snapshot entry")
		}
		content, openErr := p.secrets.Open("pppoe-snapshot:"+entry.ID, entry.Content)
		if openErr != nil {
			return openErr
		}
		restoreErrors = append(restoreErrors, filetxn.Install(entry.Path, content, 0o600))
	}
	_, reloadErr := p.runner.Run(ctx, "nmcli", "connection", "reload")
	restoreErrors = append(restoreErrors, reloadErr)
	for _, entry := range snapshot.Profiles {
		if entry.Active {
			_, err = p.runner.Run(ctx, "nmcli", "connection", "up", "id", entry.ID)
			restoreErrors = append(restoreErrors, err)
		}
	}
	return errors.Join(restoreErrors...)
}

func (p *Participant) list(ctx context.Context, active bool) ([]string, error) {
	args := []string{"-t", "--escape", "no", "-f", "NAME", "connection", "show"}
	if active {
		args = append(args, "--active")
	}
	output, err := p.runner.Run(ctx, "nmcli", args...)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(output)) == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSpace(string(output)), "\n"), nil
}

type keyfile struct {
	filename string
	content  []byte
}

func renderKeyfiles(desired DesiredUplink) []keyfile {
	uplink, parent := desired.Uplink, desired.ParentIfName
	result := []keyfile{}
	if uplink.VLANID > 0 {
		digest := sha256.Sum256([]byte(uplink.ID))
		vlanIfName := "rfp" + hex.EncodeToString(digest[:5])
		parentID := connectionPrefix + "parent:" + uplink.ID
		content := fmt.Sprintf("[connection]\nid=%s\ntype=vlan\ninterface-name=%s\n\n[vlan]\nid=%d\nparent=%s\n\n[ipv4]\nmethod=disabled\n\n[ipv6]\nmethod=ignore\n", parentID, vlanIfName, uplink.VLANID, parent)
		result = append(result, keyfile{filename: "routeforge-pppoe-parent-" + uplink.ID + ".nmconnection", content: []byte(content)})
		parent = vlanIfName
	}
	id := connectionPrefix + uplink.ID
	ifname := domain.UplinkInterfaceName(uplink, desired.ParentIfName)
	dns := strings.Join(uplink.DNS, ";")
	if dns != "" {
		dns += ";"
	}
	content := fmt.Sprintf("[connection]\nid=%s\ntype=pppoe\ninterface-name=%s\nautoconnect=true\n\n[pppoe]\nparent=%s\nusername=%s\npassword=%s\nservice=%s\n\n[ppp]\nmtu=%d\nmru=%d\n\n[ipv4]\nmethod=auto\nignore-auto-dns=%t\ndns=%s\n\n[ipv6]\nmethod=auto\n", id, ifname, parent, uplink.Username, desired.Password, uplink.ServiceName, uplink.MTU, uplink.MRU, !uplink.UsePeerDNS, dns)
	result = append(result, keyfile{filename: "routeforge-pppoe-" + uplink.ID + ".nmconnection", content: []byte(content)})
	return result
}

func within(directory, path string) bool {
	relative, err := filepath.Rel(directory, path)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
