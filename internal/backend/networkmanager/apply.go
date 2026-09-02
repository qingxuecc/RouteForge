package networkmanager

import (
	"context"
	"sort"
	"strings"

	"routeforge/internal/backend/command"
)

type Applier struct{ runner command.Runner }

func NewApplier(runner command.Runner) Applier { return Applier{runner: runner} }

// Apply creates or updates only profiles whose IDs are in the routeforge:
// namespace. Callers must provide transaction snapshot/rollback around it.
func (a Applier) Apply(ctx context.Context, profiles []Profile) error {
	for _, profile := range profiles {
		output, err := a.runner.Run(ctx, "nmcli", "-t", "-f", "NAME", "connection", "show")
		if err != nil {
			return err
		}
		if !hasConnection(string(output), profile.ID) {
			if _, err := a.runner.Run(ctx, "nmcli", "connection", "add", "type", profile.Type, "ifname", profile.IfName, "con-name", profile.ID); err != nil {
				return err
			}
		}
		keys := make([]string, 0, len(profile.Properties))
		for key := range profile.Properties {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if _, err := a.runner.Run(ctx, "nmcli", "connection", "modify", profile.ID, key, profile.Properties[key]); err != nil {
				return err
			}
		}
		if _, err := a.runner.Run(ctx, "nmcli", "connection", "up", "id", profile.ID); err != nil {
			return err
		}
	}
	return nil
}

func hasConnection(output, id string) bool {
	for _, name := range strings.Split(strings.TrimSpace(output), "\n") {
		if name == id {
			return true
		}
	}
	return false
}
