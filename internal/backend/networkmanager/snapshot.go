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
		ids[profile.ID], paths[path] = true, true
	}
	return nil
}
