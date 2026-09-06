package wireguard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/domain"
	"routeforge/internal/security"
)

const participantName = "wireguard"

type DesiredTunnel struct {
	Tunnel  domain.WireGuardTunnel
	Secrets domain.WireGuardSecrets
}

type encryptedSnapshot struct {
	Interfaces map[string]snapshotEntry `json:"interfaces"`
}

type snapshotEntry struct {
	Present bool                   `json:"present"`
	Config  domain.EncryptedSecret `json:"config,omitempty"`
}

type Participant struct {
	runner    command.Runner
	secrets   *security.SecretStore
	temporary string
	desired   []DesiredTunnel
}

func NewParticipant(runner command.Runner, secrets *security.SecretStore, temporary string, desired []DesiredTunnel) *Participant {
	return &Participant{runner: runner, secrets: secrets, temporary: temporary, desired: append([]DesiredTunnel(nil), desired...)}
}

func (p *Participant) Name() string { return participantName }

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	snapshot := encryptedSnapshot{Interfaces: make(map[string]snapshotEntry, len(p.desired))}
	for _, desired := range p.desired {
		output, err := p.runner.Run(ctx, "wg", "showconf", desired.Tunnel.InterfaceName)
		if err != nil {
			if isMissingInterface(err) {
				snapshot.Interfaces[desired.Tunnel.InterfaceName] = snapshotEntry{}
				continue
			}
			return nil, err
		}
		envelope, err := p.secrets.Seal("wireguard-snapshot:"+desired.Tunnel.InterfaceName, output)
		if err != nil {
			return nil, err
		}
		snapshot.Interfaces[desired.Tunnel.InterfaceName] = snapshotEntry{Present: true, Config: envelope}
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	for _, desired := range p.desired {
		if err := p.applyConfig(ctx, desired.Tunnel.InterfaceName, renderConfig(desired)); err != nil {
			return err
		}
	}
	return nil
}

func (p *Participant) Health(ctx context.Context) error {
	for _, desired := range p.desired {
		publicKey, err := p.runner.Run(ctx, "wg", "show", desired.Tunnel.InterfaceName, "public-key")
		if err != nil {
			return fmt.Errorf("check WireGuard interface %s: %w", desired.Tunnel.InterfaceName, err)
		}
		if strings.TrimSpace(string(publicKey)) != desired.Tunnel.PublicKey {
			return fmt.Errorf("WireGuard interface %s public key does not match", desired.Tunnel.InterfaceName)
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot encryptedSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode WireGuard snapshot: %w", err)
	}
	names := make([]string, 0, len(snapshot.Interfaces))
	for name := range snapshot.Interfaces {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := snapshot.Interfaces[name]
		if !entry.Present {
			continue
		}
		config, err := p.secrets.Open("wireguard-snapshot:"+name, entry.Config)
		if err != nil {
			return err
		}
		if err := p.applyConfig(ctx, name, config); err != nil {
			return err
		}
	}
	return nil
}

func (p *Participant) applyConfig(ctx context.Context, interfaceName string, config []byte) error {
	file, err := os.CreateTemp(p.temporary, ".routeforge-wireguard-*.conf")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(config); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := p.runner.Run(ctx, "wg", "setconf", interfaceName, filepath.Clean(path)); err != nil {
		return fmt.Errorf("apply WireGuard interface %s: %w", interfaceName, err)
	}
	return nil
}

func renderConfig(desired DesiredTunnel) []byte {
	var result strings.Builder
	result.WriteString("[Interface]\nPrivateKey = " + desired.Secrets.PrivateKey + "\n")
	result.WriteString(fmt.Sprintf("ListenPort = %d\n", desired.Tunnel.ListenPort))
	for _, peer := range desired.Tunnel.Peers {
		result.WriteString("\n[Peer]\nPublicKey = " + peer.PublicKey + "\n")
		if psk := desired.Secrets.PresharedKeys[peer.ID]; psk != "" {
			result.WriteString("PresharedKey = " + psk + "\n")
		}
		result.WriteString("AllowedIPs = " + strings.Join(peer.AllowedIPs, ", ") + "\n")
		if peer.Endpoint != "" {
			result.WriteString("Endpoint = " + peer.Endpoint + "\n")
		}
		if peer.PersistentKeepalive > 0 {
			result.WriteString(fmt.Sprintf("PersistentKeepalive = %d\n", peer.PersistentKeepalive))
		}
	}
	return []byte(result.String())
}

func isMissingInterface(err error) bool {
	return errors.Is(err, os.ErrNotExist) || strings.Contains(strings.ToLower(err.Error()), "no such device")
}
