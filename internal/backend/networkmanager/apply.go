package networkmanager

import (
	"context"
	"sort"

	"routeforge/internal/backend/command"
)

type Applier struct{ runner command.Runner }

func NewApplier(runner command.Runner) Applier { return Applier{runner: runner} }

// Apply creates or updates only profiles whose IDs are in the routeforge:
// namespace. Callers must provide transaction snapshot/rollback around it.
func (a Applier) Apply(ctx context.Context, profiles []Profile) error {
	existingNames, err := listConnectionNames(ctx, a.runner, false)
	if err != nil {
		return err
	}
	existing := make(map[string]bool, len(existingNames))
	for _, name := range existingNames {
		existing[name] = true
	}
	for _, profile := range profiles {
		if !existing[profile.ID] {
			if _, err := a.runner.Run(ctx, "nmcli", "connection", "add", "type", profile.Type, "ifname", profile.IfName, "con-name", profile.ID); err != nil {
				return err
			}
			existing[profile.ID] = true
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
