package networkmanager

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"routeforge/internal/backend/command"
)

const participantName = "networkmanager"

type Participant struct {
	runner               command.Runner
	applier              Applier
	connectionsDirectory string
	profiles             []Profile
	takeoverConnections  map[string]string
	health               HealthConfig
}

func NewParticipant(runner command.Runner, connectionsDirectory string, profiles []Profile) *Participant {
	return NewParticipantWithHealth(runner, connectionsDirectory, profiles, HealthConfig{})
}

func NewParticipantWithHealth(runner command.Runner, connectionsDirectory string, profiles []Profile, health HealthConfig) *Participant {
	return NewParticipantWithHealthAndTakeovers(runner, connectionsDirectory, profiles, nil, health)
}

func NewParticipantWithHealthAndTakeovers(runner command.Runner, connectionsDirectory string, profiles []Profile, takeoverConnectionIDs []string, health HealthConfig) *Participant {
	takeovers := make([]ConnectionTakeover, 0, len(takeoverConnectionIDs))
	for _, id := range takeoverConnectionIDs {
		takeovers = append(takeovers, ConnectionTakeover{ID: id})
	}
	return NewParticipantWithHealthAndTakeoverMappings(runner, connectionsDirectory, profiles, takeovers, health)
}

type ConnectionTakeover struct {
	ID            string
	ReplacementID string
}

func NewParticipantWithHealthAndTakeoverMappings(runner command.Runner, connectionsDirectory string, profiles []Profile, takeoverMappings []ConnectionTakeover, health HealthConfig) *Participant {
	health.InterfaceMACs = cloneStrings(health.InterfaceMACs)
	takeovers := make(map[string]string, len(takeoverMappings))
	for _, takeover := range takeoverMappings {
		if id := strings.TrimSpace(takeover.ID); id != "" {
			takeovers[id] = strings.TrimSpace(takeover.ReplacementID)
		}
	}
	return &Participant{runner: runner, applier: NewApplier(runner), connectionsDirectory: filepath.Clean(connectionsDirectory), profiles: append([]Profile(nil), profiles...), takeoverConnections: takeovers, health: health}
}

func (p *Participant) Name() string { return participantName }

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
		if _, takeover := p.takeoverConnections[id]; takeover {
			if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
				return fmt.Errorf("delete adopted connection %s: %w", id, err)
			}
			continue
		}
		if ownsConnection(id) && !desired[id] {
			if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
				return fmt.Errorf("delete obsolete connection %s: %w", id, err)
			}
		}
	}
	return p.applier.Apply(ctx, p.profiles)
}

func (p *Participant) snapshotsConnection(id string) bool {
	_, takeover := p.takeoverConnections[id]
	return ownsConnection(id) || takeover
}

func ownsConnection(id string) bool {
	return strings.HasPrefix(id, "routeforge:") && !strings.HasPrefix(id, "routeforge:pppoe:")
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
