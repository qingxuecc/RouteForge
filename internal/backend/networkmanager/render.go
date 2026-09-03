package networkmanager

import (
	"fmt"

	"routeforge/internal/domain"
)

// Profile is a backend-neutral representation of the NetworkManager settings
// RouteForge owns. A later D-Bus applier serializes it without parsing nmcli
// human-readable output.
type Profile struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	IfName     string            `json:"ifname"`
	Properties map[string]string `json:"properties"`
}

type RenderInput struct {
	Config         domain.ConfigSnapshot
	InterfaceNames map[string]string
}

func Render(input RenderInput) ([]Profile, error) {
	profiles := []Profile{bridge(input.Config.LAN)}
	for _, id := range input.Config.LAN.PortInterfaceIDs {
		name, exists := input.InterfaceNames[id]
		if !exists || name == "" {
			return nil, fmt.Errorf("managed bridge port %s has no observed ifname", id)
		}
		profiles = append(profiles, bridgePort(id, name, input.Config.LAN.BridgeName))
	}
	for _, item := range input.Config.Interfaces {
		if item.Purpose != domain.PurposeWAN {
			continue
		}
		name, exists := input.InterfaceNames[item.ID]
		if !exists || name == "" {
			return nil, fmt.Errorf("managed WAN %s has no observed ifname", item.ID)
		}
		profiles = append(profiles, wan(item, name))
	}
	return profiles, nil
}

func bridge(lan domain.LANConfig) Profile {
	return Profile{ID: "routeforge:bridge:" + lan.BridgeName, Type: "bridge", IfName: lan.BridgeName, Properties: map[string]string{
		"connection.id": "routeforge:bridge:" + lan.BridgeName, "connection.type": "bridge", "connection.interface-name": lan.BridgeName,
		"bridge.stp": "false", "ipv4.method": "manual", "ipv4.addresses": lan.CIDR, "ipv4.never-default": "yes", "ipv6.method": "ignore",
	}}
}

func bridgePort(id, ifname, bridgeName string) Profile {
	return Profile{ID: "routeforge:port:" + id, Type: "ethernet", IfName: ifname, Properties: map[string]string{
		"connection.id": "routeforge:port:" + id, "connection.type": "ethernet", "connection.interface-name": ifname,
		"connection.controller": bridgeName, "connection.port-type": "bridge", "ipv4.method": "disabled", "ipv6.method": "ignore",
	}}
}

func wan(item domain.ManagedInterface, ifname string) Profile {
	properties := map[string]string{
		"connection.id": "routeforge:wan:" + item.ID, "connection.type": "ethernet", "connection.interface-name": ifname,
		"802-3-ethernet.mtu": fmt.Sprint(item.MTU), "ipv6.method": "ignore",
	}
	if item.DefaultRoute {
		properties["ipv4.never-default"] = "no"
	} else {
		properties["ipv4.never-default"] = "yes"
	}
	if item.IPv4.Method == domain.IPv4DHCP {
		properties["ipv4.method"] = "auto"
		// Clear values left by a previous static configuration. nmcli modify
		// otherwise preserves properties that are omitted from this update.
		properties["ipv4.addresses"] = ""
		properties["ipv4.gateway"] = ""
		properties["ipv4.dns"] = ""
	} else {
		properties["ipv4.method"] = "manual"
		properties["ipv4.addresses"] = item.IPv4.CIDR
		properties["ipv4.gateway"] = item.IPv4.Gateway
		if len(item.IPv4.DNS) > 0 {
			properties["ipv4.dns"] = joinDNS(item.IPv4.DNS)
		}
	}
	return Profile{ID: "routeforge:wan:" + item.ID, Type: "ethernet", IfName: ifname, Properties: properties}
}

func joinDNS(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ","
		}
		result += value
	}
	return result
}
