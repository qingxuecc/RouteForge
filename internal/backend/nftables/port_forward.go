package nftables

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

func renderPortForwards(input RenderInput, lan netip.Prefix, dockerNetworks []domain.DockerNetwork) (string, string, error) {
	var filterRules strings.Builder
	var natRules strings.Builder
	seen := make(map[string]bool, len(input.PortForwards))
	ordered := append([]domain.PortForward(nil), input.PortForwards...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Protocol != ordered[j].Protocol {
			return ordered[i].Protocol < ordered[j].Protocol
		}
		if ordered[i].ExternalPort != ordered[j].ExternalPort {
			return ordered[i].ExternalPort < ordered[j].ExternalPort
		}
		return ordered[i].ID < ordered[j].ID
	})
	for _, item := range ordered {
		if item.ID == "" || !item.Protocol.Valid() || item.ExternalPort == 0 || item.TargetPort == 0 {
			return "", "", fmt.Errorf("port forward %q is invalid", item.ID)
		}
		if item.WANInterfaceID != input.WANInterfaceID {
			return "", "", fmt.Errorf("port forward %s references a different WAN interface", item.ID)
		}
		key := fmt.Sprintf("%s/%d", item.Protocol, item.ExternalPort)
		if seen[key] {
			return "", "", fmt.Errorf("duplicate WAN port forward %s", key)
		}
		seen[key] = true
		target, err := netip.ParseAddr(item.TargetIP)
		if err != nil || !target.Is4() {
			return "", "", fmt.Errorf("port forward %s target must be an IPv4 address", item.ID)
		}
		oif, allowedContainerID, err := targetInterface(item, target, input.LAN.BridgeName, lan, input.Docker, dockerNetworks)
		if err != nil {
			return "", "", fmt.Errorf("port forward %s: %w", item.ID, err)
		}
		if input.Docker.PublishedPortConflicts(item.Protocol, item.ExternalPort, allowedContainerID, item.TargetPort) {
			return "", "", fmt.Errorf("port forward %s conflicts with a Docker published port", item.ID)
		}
		comment := "routeforge:port-forward:" + item.ID
		filterRules.WriteString(fmt.Sprintf("    iifname %q oifname %q ip daddr %s %s dport %d ct state new ct status dnat ct original proto-dst %d accept comment %q\n",
			input.WANIfName, oif, target, item.Protocol, item.TargetPort, item.ExternalPort, comment))
		natRules.WriteString(fmt.Sprintf("    iifname %q fib daddr type local %s dport %d dnat to %s:%d comment %q\n",
			input.WANIfName, item.Protocol, item.ExternalPort, target, item.TargetPort, comment))
	}
	return filterRules.String(), natRules.String(), nil
}

func targetInterface(item domain.PortForward, target netip.Addr, lanInterface string, lan netip.Prefix, inventory domain.DockerInventory, dockerNetworks []domain.DockerNetwork) (string, string, error) {
	switch item.TargetZone {
	case domain.ZoneLAN:
		if !lan.Contains(target) || target == lan.Addr() {
			return "", "", fmt.Errorf("LAN target is outside the client subnet")
		}
		return lanInterface, "", nil
	case domain.ZoneDocker:
		if !inventory.Available {
			return "", "", fmt.Errorf("Docker Engine is unavailable")
		}
		network, ok := inventory.ResolvePublishedTarget(target, item.Protocol, item.TargetPort)
		if !ok {
			return "", "", fmt.Errorf("Docker target is not a published container port on a bridge network")
		}
		for _, candidate := range dockerNetworks {
			if candidate.ID == network.Network.ID {
				return candidate.InterfaceName, network.ContainerID, nil
			}
		}
		return "", "", fmt.Errorf("Docker target bridge is unavailable")
	default:
		return "", "", fmt.Errorf("target Zone must be lan or docker")
	}
}
