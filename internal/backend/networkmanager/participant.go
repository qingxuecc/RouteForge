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
	health               HealthConfig
}

func NewParticipant(runner command.Runner, connectionsDirectory string, profiles []Profile) *Participant {
	return NewParticipantWithHealth(runner, connectionsDirectory, profiles, HealthConfig{})
}

func NewParticipantWithHealth(runner command.Runner, connectionsDirectory string, profiles []Profile, health HealthConfig) *Participant {
	health.InterfaceMACs = cloneStrings(health.InterfaceMACs)
	return &Participant{runner: runner, applier: NewApplier(runner), connectionsDirectory: filepath.Clean(connectionsDirectory), profiles: append([]Profile(nil), profiles...), health: health}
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
		if ownsConnection(id) && !desired[id] {
			if _, err := p.runner.Run(ctx, "nmcli", "connection", "delete", "id", id); err != nil {
				return fmt.Errorf("delete obsolete connection %s: %w", id, err)
			}
		}
	}
	return p.applier.Apply(ctx, p.profiles)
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
