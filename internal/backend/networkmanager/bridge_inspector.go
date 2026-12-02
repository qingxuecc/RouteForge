package networkmanager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"routeforge/internal/backend/command"
	backendnmcli "routeforge/internal/backend/nmcli"
	"routeforge/internal/domain"
)

type bridgeInterfaceDiscoverer interface {
	Interfaces(context.Context) ([]domain.ObservedInterface, error)
}

// BridgeInspector adapts Linux sysfs and NetworkManager metadata into a small,
// read-only bridge inventory. Policy and adoption decisions live in service.
type BridgeInspector struct {
	runner               command.Runner
	discoverer           bridgeInterfaceDiscoverer
	sysfsRoot            string
	connectionsDirectory string
}

func NewBridgeInspector(runner command.Runner, discoverer bridgeInterfaceDiscoverer, sysfsRoot string, connectionDirectories ...string) *BridgeInspector {
	if sysfsRoot == "" {
		sysfsRoot = "/sys/class/net"
	}
	connectionsDirectory := "/etc/NetworkManager/system-connections"
	if len(connectionDirectories) > 0 && connectionDirectories[0] != "" {
		connectionsDirectory = connectionDirectories[0]
	}
	return &BridgeInspector{runner: runner, discoverer: discoverer, sysfsRoot: filepath.Clean(sysfsRoot), connectionsDirectory: filepath.Clean(connectionsDirectory)}
}

func (i *BridgeInspector) Bridges(ctx context.Context) ([]domain.ObservedBridge, error) {
	interfaces, err := i.discoverer.Interfaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover bridge interfaces: %w", err)
	}
	connections, err := backendnmcli.ListConnections(ctx, i.runner)
	if err != nil {
		return nil, err
	}
	result := make([]domain.ObservedBridge, 0)
	interfacesByName := make(map[string]domain.ObservedInterface, len(interfaces))
	for _, item := range interfaces {
		interfacesByName[item.IfName] = item
	}
	for _, item := range interfaces {
		bridgeDirectory := filepath.Join(i.sysfsRoot, item.IfName, "bridge")
		if info, err := os.Stat(bridgeDirectory); err != nil || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(i.sysfsRoot, item.IfName, "brif"))
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("read bridge ports for %s: %w", item.IfName, err)
		}
		ports := make([]domain.ObservedBridgePort, 0, len(entries))
		devices := map[string]bool{item.IfName: true}
		for _, entry := range entries {
			port := interfacesByName[entry.Name()]
			ports = append(ports, domain.ObservedBridgePort{IfName: entry.Name(), MAC: port.MAC, MTU: port.MTU})
			devices[entry.Name()] = true
		}
		sort.Slice(ports, func(left, right int) bool { return ports[left].IfName < ports[right].IfName })
		related := make([]domain.NetworkManagerConnection, 0)
		for _, connection := range connections {
			if !devices[connection.Device] && !(connection.Type == "bridge" && connection.ID == item.IfName) {
				continue
			}
			related = append(related, domain.NetworkManagerConnection{
				ID: connection.ID, UUID: connection.UUID, Type: connection.Type, Device: connection.Device,
				SnapshotEligible: withinDirectory(i.connectionsDirectory, filepath.Clean(connection.Path)),
			})
		}
		sort.Slice(related, func(left, right int) bool { return related[left].ID < related[right].ID })
		result = append(result, domain.ObservedBridge{
			IfName: item.IfName, MAC: item.MAC, MTU: item.MTU,
			Addresses: append([]string(nil), item.Addresses...), Ports: ports, Connections: related,
		})
	}
	sort.Slice(result, func(left, right int) bool { return result[left].IfName < result[right].IfName })
	return result, nil
}
