package domain

import "net/netip"

type DockerPublishedTarget struct {
	Network     DockerNetwork
	ContainerID string
}

// ResolvePublishedTarget returns the Docker bridge carrying a container IP
// only when Docker already publishes the requested container port.
func (inventory DockerInventory) ResolvePublishedTarget(target netip.Addr, protocol TransportProtocol, port uint16) (DockerPublishedTarget, bool) {
	if !inventory.Available {
		return DockerPublishedTarget{}, false
	}
	bridgeNetworks := make(map[string]DockerNetwork)
	for _, network := range inventory.Networks {
		if network.Driver == "bridge" && network.InterfaceName != "" {
			bridgeNetworks[network.ID] = network
		}
	}
	publishedContainers := make(map[string]bool)
	for _, published := range inventory.PublishedPorts {
		if published.ContainerPort == port && published.Protocol == string(protocol) {
			publishedContainers[published.ContainerID] = true
		}
	}
	for _, container := range inventory.Containers {
		if !publishedContainers[container.ID] {
			continue
		}
		for _, attachment := range container.Networks {
			address, err := netip.ParseAddr(attachment.IPv4Address)
			network, bridge := bridgeNetworks[attachment.NetworkID]
			if err == nil && address == target && bridge {
				return DockerPublishedTarget{Network: network, ContainerID: container.ID}, true
			}
		}
	}
	return DockerPublishedTarget{}, false
}

// PublishedPortConflicts reports whether Docker already owns the WAN-facing
// protocol/port. A matching Docker target is allowed because the RouteForge
// object authorizes that exact published service rather than shadowing it.
func (inventory DockerInventory) PublishedPortConflicts(protocol TransportProtocol, externalPort uint16, allowedContainerID string, allowedTargetPort uint16) bool {
	if !inventory.Available {
		return false
	}
	for _, published := range inventory.PublishedPorts {
		if published.Protocol != string(protocol) || published.HostPort != externalPort || published.Exposure == DockerExposureLoopback {
			continue
		}
		if published.ContainerID == allowedContainerID && published.ContainerPort == allowedTargetPort {
			continue
		}
		return true
	}
	return false
}
