package discovery

import (
	"context"
	"net"
	"sort"

	"routeforge/internal/domain"
)

// Discoverer abstracts system discovery. The MVP implementation intentionally
// only reads operating-system interfaces; NetworkManager ownership is added by
// the Linux backend without changing the API model.
type Discoverer interface {
	Interfaces(ctx context.Context) ([]domain.ObservedInterface, error)
}

type SystemDiscoverer struct{}

func NewSystemDiscoverer() SystemDiscoverer { return SystemDiscoverer{} }

func (SystemDiscoverer) Interfaces(_ context.Context) ([]domain.ObservedInterface, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	result := make([]domain.ObservedInterface, 0, len(interfaces))
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			return nil, err
		}
		addressStrings := make([]string, 0, len(addresses))
		for _, address := range addresses {
			addressStrings = append(addressStrings, address.String())
		}
		result = append(result, domain.ObservedInterface{
			ObservedID: "ifname:" + iface.Name,
			IfName:     iface.Name,
			MAC:        iface.HardwareAddr.String(),
			MTU:        iface.MTU,
			Flags:      flags(iface.Flags),
			Addresses:  addressStrings,
			IsLoopback: iface.Flags&net.FlagLoopback != 0,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].IfName < result[j].IfName })
	return result, nil
}

func flags(value net.Flags) []string {
	result := make([]string, 0, 4)
	if value&net.FlagUp != 0 {
		result = append(result, "up")
	}
	if value&net.FlagBroadcast != 0 {
		result = append(result, "broadcast")
	}
	if value&net.FlagMulticast != 0 {
		result = append(result, "multicast")
	}
	if value&net.FlagPointToPoint != 0 {
		result = append(result, "point_to_point")
	}
	return result
}
