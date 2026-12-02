package networkmanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"routeforge/internal/backend/filetxn"
	backendnmcli "routeforge/internal/backend/nmcli"
)

type participantSnapshot struct {
	Profiles []profileSnapshot `json:"profiles"`
}
type profileSnapshot struct {
	ID     string           `json:"id"`
	Path   string           `json:"path"`
	Active bool             `json:"active"`
	File   filetxn.Snapshot `json:"file"`
}

func (p *Participant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	connections, err := backendnmcli.ListConnectionFiles(ctx, p.runner)
	if err != nil {
		return nil, err
	}
	activeNames, err := listConnectionNames(ctx, p.runner, true)
	if err != nil {
		return nil, err
	}
	active := stringSet(activeNames)
	snapshot := participantSnapshot{Profiles: make([]profileSnapshot, 0, len(connections))}
	capturedTakeovers := make(map[string]bool, len(p.takeoverConnections))
	existingConnections := make(map[string]bool, len(connections))
	for _, connection := range connections {
		existingConnections[connection.ID] = true
		if !p.snapshotsConnection(connection.ID) {
			continue
		}
		path := filepath.Clean(strings.TrimSpace(connection.Path))
		if path == "." || !withinDirectory(p.connectionsDirectory, path) {
			return nil, fmt.Errorf("connection %s returned unsafe keyfile path %q", connection.ID, path)
		}
		file, err := filetxn.Capture(path)
		if err != nil {
			return nil, fmt.Errorf("snapshot connection %s: %w", connection.ID, err)
		}
		if !file.Exists {
			return nil, fmt.Errorf("connection %s keyfile %s does not exist", connection.ID, path)
		}
		snapshot.Profiles = append(snapshot.Profiles, profileSnapshot{ID: connection.ID, Path: path, Active: active[connection.ID], File: file})
		if _, takeover := p.takeoverConnections[connection.ID]; takeover {
			capturedTakeovers[connection.ID] = true
		}
	}
	for id, replacementID := range p.takeoverConnections {
		if !capturedTakeovers[id] && (replacementID == "" || !existingConnections[replacementID]) {
			return nil, fmt.Errorf("adopted NetworkManager connection %s no longer exists", id)
		}
	}
	sort.Slice(snapshot.Profiles, func(i, j int) bool { return snapshot.Profiles[i].ID < snapshot.Profiles[j].ID })
	if err := p.validateSnapshot(snapshot); err != nil {
		return nil, fmt.Errorf("validate NetworkManager snapshot: %w", err)
	}
	return json.Marshal(snapshot)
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
		if !p.snapshotsConnection(id) {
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
		if !p.snapshotsConnection(profile.ID) || !withinDirectory(p.connectionsDirectory, path) {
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
		ids[profile.ID], paths[path] = true, true
	}
	return nil
}
