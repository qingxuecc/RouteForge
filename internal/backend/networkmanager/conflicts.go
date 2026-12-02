package networkmanager

import (
	"context"
	"fmt"
	"strings"

	"routeforge/internal/backend/command"
	backendnmcli "routeforge/internal/backend/nmcli"
	"routeforge/internal/domain"
)

// ValidateProfileOwnership is the final backend guard before a ChangeSet is
// built. It rejects active external profiles on bridge resources unless the
// profile was explicitly recorded for transactional takeover.
func ValidateProfileOwnership(ctx context.Context, runner command.Runner, config domain.ConfigSnapshot, interfaceNames map[string]string, observed []domain.ObservedInterface) error {
	connections, err := backendnmcli.ListConnections(ctx, runner)
	if err != nil {
		return err
	}
	desiredDevices := make(map[string]bool)
	desiredBridges := make(map[string]bool)
	allowed := make(map[string]bool)
	replacements := make(map[string]string)
	for _, segment := range config.Segments {
		desiredDevices[segment.BridgeName] = true
		desiredBridges[segment.BridgeName] = true
		for _, attachment := range segment.Attachments {
			if name := interfaceNames[attachment.InterfaceID]; name != "" {
				desiredDevices[name] = true
			}
		}
		for _, id := range segment.TakeoverConnectionIDs {
			id = strings.TrimSpace(id)
			allowed[id] = true
			replacements[id] = "routeforge:bridge:" + segment.BridgeName
		}
	}
	if len(config.Segments) == 0 {
		desiredDevices[config.LAN.BridgeName] = true
		desiredBridges[config.LAN.BridgeName] = true
		for _, id := range config.LAN.PortInterfaceIDs {
			if name := interfaceNames[id]; name != "" {
				desiredDevices[name] = true
			}
		}
	}
	foundAllowed := make(map[string]bool)
	existingIDs := make(map[string]bool, len(connections))
	bridgeHasProfile := make(map[string]bool)
	for _, connection := range connections {
		existingIDs[connection.ID] = true
		if allowed[connection.ID] {
			foundAllowed[connection.ID] = true
		}
		if desiredBridges[connection.Device] && (connection.Type == "bridge" || connection.ID == "routeforge:bridge:"+connection.Device) {
			bridgeHasProfile[connection.Device] = true
		}
		if connection.Device == "" || !desiredDevices[connection.Device] || ownsConnection(connection.ID) || allowed[connection.ID] {
			continue
		}
		return fmt.Errorf("NetworkManager profile %s already controls desired bridge resource %s; import the bridge before applying", connection.ID, connection.Device)
	}
	for id := range allowed {
		if id != "" && !foundAllowed[id] && !existingIDs[replacements[id]] {
			return fmt.Errorf("adopted NetworkManager profile %s no longer exists", id)
		}
	}
	if len(config.Segments) > 0 {
		for _, item := range observed {
			if desiredBridges[item.IfName] && !bridgeHasProfile[item.IfName] {
				return fmt.Errorf("existing bridge interface %s has no snapshottable NetworkManager profile", item.IfName)
			}
		}
	}
	return nil
}
