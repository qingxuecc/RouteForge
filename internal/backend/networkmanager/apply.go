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
			// connection.type is immutable and is already supplied when a
			// profile is created. Including it in nmcli modify fails even when
			// the requested value is unchanged.
			if key == "connection.type" {
				continue
			}
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			left, right := propertyPriority(keys[i]), propertyPriority(keys[j])
			if left != right {
				return left < right
			}
			return keys[i] < keys[j]
		})
		modifyArguments := []string{"connection", "modify", profile.ID}
		for _, key := range keys {
			modifyArguments = append(modifyArguments, key, profile.Properties[key])
		}
		if _, err := a.runner.Run(ctx, "nmcli", modifyArguments...); err != nil {
			return err
		}
		if _, err := a.runner.Run(ctx, "nmcli", "connection", "up", "id", profile.ID); err != nil {
			return err
		}
	}
	return nil
}

func propertyPriority(key string) int {
	// Some NetworkManager settings have ordering constraints. In particular,
	// connection.port-type must exist before connection.controller, and the
	// IPv4 method should be selected before assigning or clearing its values.
	switch key {
	case "connection.id":
		return 10
	case "connection.interface-name":
		return 30
	case "connection.port-type":
		return 40
	case "connection.controller":
		return 50
	case "ipv4.method":
		return 60
	case "ipv4.addresses":
		return 70
	case "ipv4.gateway":
		return 80
	case "ipv4.dns":
		return 90
	default:
		return 100
	}
}
