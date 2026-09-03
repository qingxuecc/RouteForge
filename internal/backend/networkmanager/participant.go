package networkmanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"sort"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/filetxn"
)

const participantName = "networkmanager"

type Participant struct {
	runner               command.Runner
	applier              Applier
	connectionsDirectory string
	profiles             []Profile
	health               HealthConfig
}

type HealthConfig struct {
	InterfaceMACs       map[string]string
	LANBridge           string
	LANCIDR             string
	WANIfName           string
	WANGateway          string
	RequireDefaultRoute bool
}

type participantSnapshot struct {
	Profiles []profileSnapshot `json:"profiles"`
}

type profileSnapshot struct {
	ID     string           `json:"id"`
	Path   string           `json:"path"`
	Active bool             `json:"active"`
	File   filetxn.Snapshot `json:"file"`
}

func NewParticipant(runner command.Runner, connectionsDirectory string, profiles []Profile) *Participant {
	return NewParticipantWithHealth(runner, connectionsDirectory, profiles, HealthConfig{})
}

func NewParticipantWithHealth(runner command.Runner, connectionsDirectory string, profiles []Profile, health HealthConfig) *Participant {
	health.InterfaceMACs = cloneStrings(health.InterfaceMACs)
	return &Participant{
		runner:               runner,
		applier:              NewApplier(runner),
		connectionsDirectory: filepath.Clean(connectionsDirectory),
		profiles:             append([]Profile(nil), profiles...),
		health:               health,
	}
}

func (p *Participant) Name() string { return participantName }

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	names, err := listConnectionNames(ctx, p.runner, false)
	if err != nil {
		return nil, err
	}
	activeNames, err := listConnectionNames(ctx, p.runner, true)
	if err != nil {
		return nil, err
	}
	active := stringSet(activeNames)
	snapshot := participantSnapshot{Profiles: make([]profileSnapshot, 0, len(names))}
	for _, id := range names {
		if !strings.HasPrefix(id, "routeforge:") {
			continue
		}
		output, err := p.runner.Run(ctx, "nmcli", "--escape", "no", "-g", "GENERAL.FILENAME", "connection", "show", "id", id)
		if err != nil {
			return nil, fmt.Errorf("find keyfile for %s: %w", id, err)
		}
		path := filepath.Clean(strings.TrimSpace(string(output)))
		if path == "." || !withinDirectory(p.connectionsDirectory, path) {
			return nil, fmt.Errorf("connection %s returned unsafe keyfile path %q", id, path)
		}
		file, err := filetxn.Capture(path)
		if err != nil {
			return nil, fmt.Errorf("snapshot connection %s: %w", id, err)
		}
		if !file.Exists {
			return nil, fmt.Errorf("connection %s keyfile %s does not exist", id, path)
		}
		snapshot.Profiles = append(snapshot.Profiles, profileSnapshot{ID: id, Path: path, Active: active[id], File: file})
	}
	sort.Slice(snapshot.Profiles, func(i, j int) bool { return snapshot.Profiles[i].ID < snapshot.Profiles[j].ID })
	if err := p.validateSnapshot(snapshot); err != nil {
		return nil, fmt.Errorf("validate NetworkManager snapshot: %w", err)
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	existing, err := listConnectionNames(ctx, p.runner, false)
	if err != nil {
		return err
	}
	desired := make(map[string]bool, len(p.profiles))
	for _, profile := range p.profiles {
		desired[profile.ID] = true
	}
	for _, id := range existing {
		if strings.HasPrefix(id, "routeforge:") && !desired[id] {
			if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
				return fmt.Errorf("delete obsolete connection %s: %w", id, err)
			}
		}
	}
	return p.applier.Apply(ctx, p.profiles)
}

func (p *Participant) Health(ctx context.Context) error {
	active, err := listConnectionNames(ctx, p.runner, true)
	if err != nil {
		return err
	}
	activeSet := stringSet(active)
	for _, profile := range p.profiles {
		if !activeSet[profile.ID] {
			return fmt.Errorf("connection %s is not active", profile.ID)
		}
	}
	if err := p.checkInterfaceIdentities(ctx); err != nil {
		return err
	}
	if p.health.LANBridge != "" || p.health.LANCIDR != "" {
		if err := p.checkLANAddress(ctx); err != nil {
			return err
		}
	}
	if p.health.RequireDefaultRoute {
		if err := p.checkWANDefaultRoute(ctx); err != nil {
			return err
		}
	}
	return nil
}

type linkDocument struct {
	IfName           string `json:"ifname"`
	Address          string `json:"address"`
	PermanentAddress string `json:"permaddr"`
}

func (p *Participant) checkInterfaceIdentities(ctx context.Context) error {
	names := make([]string, 0, len(p.health.InterfaceMACs))
	for name := range p.health.InterfaceMACs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		output, err := p.runner.Run(ctx, "ip", "-j", "link", "show", "dev", name)
		if err != nil {
			return fmt.Errorf("inspect interface identity for %s: %w", name, err)
		}
		var links []linkDocument
		if err := json.Unmarshal(output, &links); err != nil {
			return fmt.Errorf("decode interface identity for %s: %w", name, err)
		}
		matched := false
		for _, link := range links {
			if link.IfName != name {
				continue
			}
			actual := link.PermanentAddress
			if actual == "" {
				actual = link.Address
			}
			parsed, err := net.ParseMAC(actual)
			matched = err == nil && strings.EqualFold(parsed.String(), p.health.InterfaceMACs[name])
			break
		}
		if !matched {
			return fmt.Errorf("interface %s no longer matches managed MAC %s", name, p.health.InterfaceMACs[name])
		}
	}
	return nil
}

type addressDocument struct {
	IfName   string `json:"ifname"`
	AddrInfo []struct {
		Family    string `json:"family"`
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
	} `json:"addr_info"`
}

func (p *Participant) checkLANAddress(ctx context.Context) error {
	want, err := netip.ParsePrefix(p.health.LANCIDR)
	if err != nil || !want.Addr().Is4() || p.health.LANBridge == "" {
		return fmt.Errorf("invalid LAN health expectation %q on %q", p.health.LANCIDR, p.health.LANBridge)
	}
	output, err := p.runner.Run(ctx, "ip", "-j", "address", "show", "dev", p.health.LANBridge)
	if err != nil {
		return fmt.Errorf("inspect LAN bridge %s: %w", p.health.LANBridge, err)
	}
	var links []addressDocument
	if err := json.Unmarshal(output, &links); err != nil {
		return fmt.Errorf("decode LAN bridge address state: %w", err)
	}
	for _, link := range links {
		if link.IfName != p.health.LANBridge {
			continue
		}
		for _, address := range link.AddrInfo {
			if address.Family == "inet" && address.Local == want.Addr().String() && address.PrefixLen == want.Bits() {
				return nil
			}
		}
	}
	return fmt.Errorf("LAN bridge %s does not hold expected address %s", p.health.LANBridge, want)
}

type routeDocument struct {
	Destination string `json:"dst"`
	Gateway     string `json:"gateway"`
	Device      string `json:"dev"`
}

func (p *Participant) checkWANDefaultRoute(ctx context.Context) error {
	if p.health.WANIfName == "" {
		return fmt.Errorf("missing WAN interface health expectation")
	}
	output, err := p.runner.Run(ctx, "ip", "-j", "route", "show", "default", "dev", p.health.WANIfName)
	if err != nil {
		return fmt.Errorf("inspect WAN default route on %s: %w", p.health.WANIfName, err)
	}
	var routes []routeDocument
	if err := json.Unmarshal(output, &routes); err != nil {
		return fmt.Errorf("decode WAN default route state: %w", err)
	}
	for _, route := range routes {
		if route.Destination != "default" || route.Device != p.health.WANIfName {
			continue
		}
		if p.health.WANGateway == "" || route.Gateway == p.health.WANGateway {
			return nil
		}
	}
	return fmt.Errorf("WAN %s has no expected default route", p.health.WANIfName)
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot participantSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode NetworkManager snapshot: %w", err)
	}
	if err := p.validateSnapshot(snapshot); err != nil {
		return err
	}
	var restoreErrors []error
	current, err := listConnectionNames(ctx, p.runner, false)
	if err != nil {
		return fmt.Errorf("list current NetworkManager connections before restore: %w", err)
	}
	for _, id := range current {
		if !strings.HasPrefix(id, "routeforge:") {
			continue
		}
		if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("delete current connection %s: %w", id, err))
		}
	}
	for _, profile := range snapshot.Profiles {
		if err := filetxn.Restore(profile.Path, profile.File); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("restore connection %s: %w", profile.ID, err))
		}
	}
	if _, err := p.runner.Run(ctx, "nmcli", "connection", "reload"); err != nil {
		restoreErrors = append(restoreErrors, err)
	}
	for _, profile := range snapshot.Profiles {
		if !profile.Active {
			continue
		}
		if _, err := p.runner.Run(ctx, "nmcli", "connection", "up", "id", profile.ID); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("reactivate connection %s: %w", profile.ID, err))
		}
	}
	return errors.Join(restoreErrors...)
}

func (p *Participant) validateSnapshot(snapshot participantSnapshot) error {
	ids := make(map[string]bool, len(snapshot.Profiles))
	paths := make(map[string]bool, len(snapshot.Profiles))
	for _, profile := range snapshot.Profiles {
		path := filepath.Clean(profile.Path)
		if !strings.HasPrefix(profile.ID, "routeforge:") || !withinDirectory(p.connectionsDirectory, path) {
			return fmt.Errorf("snapshot contains unsafe connection %q at %q", profile.ID, profile.Path)
		}
		if ids[profile.ID] || paths[path] {
			return fmt.Errorf("snapshot contains duplicate connection ID or path for %q", profile.ID)
		}
		if !profile.File.Exists {
			return fmt.Errorf("snapshot connection %q has no keyfile", profile.ID)
		}
		if profile.File.Mode&0o077 != 0 {
			return fmt.Errorf("snapshot connection %q has insecure keyfile mode %#o", profile.ID, profile.File.Mode)
		}
		ids[profile.ID] = true
		paths[path] = true
	}
	return nil
}

func listConnectionNames(ctx context.Context, runner command.Runner, active bool) ([]string, error) {
	args := []string{"-t", "--escape", "no", "-f", "NAME", "connection", "show"}
	if active {
		args = append(args, "--active")
	}
	output, err := runner.Run(ctx, "nmcli", args...)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil, nil
	}
	names := strings.Split(trimmed, "\n")
	for index := range names {
		names[index] = strings.TrimSpace(names[index])
	}
	return names, nil
}

func stringSet(values []string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}

func cloneStrings(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func withinDirectory(directory, path string) bool {
	relative, err := filepath.Rel(directory, path)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
