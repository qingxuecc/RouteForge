package networkmanager

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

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
	if len(input.Config.Segments) > 0 {
		return renderSegments(input)
	}
	profiles := []Profile{bridge(input.Config.LAN)}
	for _, id := range input.Config.LAN.PortInterfaceIDs {
		name, exists := input.InterfaceNames[id]
		if !exists || name == "" {
			return nil, fmt.Errorf("managed bridge port %s has no observed ifname", id)
		}
		profiles = append(profiles, bridgePort(id, name, input.Config.LAN.BridgeName))
	}
	pppoeParents := pppoeParentIDs(input.Config.Uplinks)
	for _, item := range input.Config.Interfaces {
		if item.Purpose != domain.PurposeWAN {
			continue
		}
		name, exists := input.InterfaceNames[item.ID]
		if !exists || name == "" {
			return nil, fmt.Errorf("managed WAN %s has no observed ifname", item.ID)
		}
		if pppoeParents[item.ID] {
			profiles = append(profiles, wanParent(item, name))
		} else {
			profiles = append(profiles, wan(item, name, input.Config.IPv6.WAN))
		}
	}
	for _, tunnel := range input.Config.WireGuardTunnels {
		profiles = append(profiles, wireGuard(tunnel))
	}
	return profiles, nil
}

func wireGuard(tunnel domain.WireGuardTunnel) Profile {
	properties := map[string]string{
		"connection.id": "routeforge:wireguard:" + tunnel.ID, "connection.type": "wireguard",
		"connection.interface-name": tunnel.InterfaceName, "wireguard.private-key-flags": "4",
		"ipv4.never-default": "yes", "ipv6.never-default": "yes",
	}
	var ipv4, ipv6 []string
	for _, address := range tunnel.Addresses {
		if strings.Contains(address, ":") {
			ipv6 = append(ipv6, address)
		} else {
			ipv4 = append(ipv4, address)
		}
	}
	if len(ipv4) > 0 {
		properties["ipv4.method"] = "manual"
		properties["ipv4.addresses"] = strings.Join(ipv4, ",")
	} else {
		properties["ipv4.method"] = "disabled"
	}
	if len(ipv6) > 0 {
		properties["ipv6.method"] = "manual"
		properties["ipv6.addresses"] = strings.Join(ipv6, ",")
	} else {
		properties["ipv6.method"] = "disabled"
	}
	return Profile{ID: "routeforge:wireguard:" + tunnel.ID, Type: "wireguard", IfName: tunnel.InterfaceName, Properties: properties}
}

func renderSegments(input RenderInput) ([]Profile, error) {
	segments := append([]domain.NetworkSegment(nil), input.Config.Segments...)
	sort.Slice(segments, func(i, j int) bool { return segments[i].ID < segments[j].ID })
	profiles := make([]Profile, 0)
	for _, segment := range segments {
		profiles = append(profiles, segmentBridge(segment))
		attachments := append([]domain.SegmentAttachment(nil), segment.Attachments...)
		sort.Slice(attachments, func(i, j int) bool {
			if attachments[i].InterfaceID == attachments[j].InterfaceID {
				return attachments[i].VLANID < attachments[j].VLANID
			}
			return attachments[i].InterfaceID < attachments[j].InterfaceID
		})
		for _, attachment := range attachments {
			name, exists := input.InterfaceNames[attachment.InterfaceID]
			if !exists || name == "" {
				return nil, fmt.Errorf("managed segment port %s has no observed ifname", attachment.InterfaceID)
			}
			if attachment.Mode == domain.AttachmentTagged {
				profiles = append(profiles, taggedVLAN(segment, attachment, name))
			} else {
				profiles = append(profiles, segmentAccessPort(segment, attachment, name))
			}
		}
	}
	pppoeParents := pppoeParentIDs(input.Config.Uplinks)
	for _, item := range input.Config.Interfaces {
		if item.Purpose == domain.PurposeWAN {
			name := input.InterfaceNames[item.ID]
			if name == "" {
				return nil, fmt.Errorf("managed WAN %s has no observed ifname", item.ID)
			}
			if pppoeParents[item.ID] {
				profiles = append(profiles, wanParent(item, name))
			} else {
				profiles = append(profiles, wan(item, name, input.Config.IPv6.WAN))
			}
		}
	}
	for _, tunnel := range input.Config.WireGuardTunnels {
		profiles = append(profiles, wireGuard(tunnel))
	}
	return profiles, nil
}

func pppoeParentIDs(uplinks []domain.Uplink) map[string]bool {
	result := make(map[string]bool)
	for _, uplink := range uplinks {
		if uplink.Enabled && uplink.Type == domain.UplinkPPPoE {
			result[uplink.InterfaceID] = true
		}
	}
	return result
}

func wanParent(item domain.ManagedInterface, ifname string) Profile {
	id := "routeforge:wan:" + item.ID
	return Profile{ID: id, Type: "ethernet", IfName: ifname, Properties: map[string]string{
		"connection.id": id, "connection.type": "ethernet", "connection.interface-name": ifname,
		"802-3-ethernet.mtu": fmt.Sprint(item.MTU), "ipv4.method": "disabled", "ipv6.method": "disabled",
	}}
}

func segmentBridge(segment domain.NetworkSegment) Profile {
	return bridge(domain.LANConfig{BridgeName: segment.BridgeName, CIDR: segment.IPv4CIDR})
}

func segmentAccessPort(segment domain.NetworkSegment, attachment domain.SegmentAttachment, ifname string) Profile {
	if segment.ID == "lan" {
		return bridgePort(attachment.InterfaceID, ifname, segment.BridgeName)
	}
	id := "routeforge:port:" + segment.ID + ":" + attachment.InterfaceID
	profile := bridgePort(segment.ID+":"+attachment.InterfaceID, ifname, segment.BridgeName)
	profile.ID = id
	profile.Properties["connection.id"] = id
	return profile
}

func taggedVLAN(segment domain.NetworkSegment, attachment domain.SegmentAttachment, parent string) Profile {
	id := fmt.Sprintf("routeforge:vlan:%s:%s:%d", segment.ID, attachment.InterfaceID, attachment.VLANID)
	digest := sha256.Sum256([]byte(id))
	ifname := fmt.Sprintf("rfv%x", digest[:6])
	return Profile{ID: id, Type: "vlan", IfName: ifname, Properties: map[string]string{
		"connection.id": id, "connection.type": "vlan", "connection.interface-name": ifname,
		"connection.controller": segment.BridgeName, "connection.port-type": "bridge",
		"vlan.parent": parent, "vlan.id": fmt.Sprint(attachment.VLANID), "ipv4.method": "disabled", "ipv6.method": "ignore",
	}}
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
		"connection.controller": bridgeName, "connection.port-type": "bridge",
	}}
}

func wan(item domain.ManagedInterface, ifname string, ipv6Configs ...domain.IPv6WANConfig) Profile {
	ipv6 := domain.IPv6WANConfig{Mode: domain.IPv6WANDisabled}
	if len(ipv6Configs) > 0 {
		ipv6 = ipv6Configs[0]
	}
	properties := map[string]string{
		"connection.id": "routeforge:wan:" + item.ID, "connection.type": "ethernet", "connection.interface-name": ifname,
		"802-3-ethernet.mtu": fmt.Sprint(item.MTU),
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
	applyWANIPv6(properties, ipv6)
	return Profile{ID: "routeforge:wan:" + item.ID, Type: "ethernet", IfName: ifname, Properties: properties}
}

func applyWANIPv6(properties map[string]string, config domain.IPv6WANConfig) {
	switch config.Mode {
	case domain.IPv6WANDHCPv6PD:
		properties["ipv6.method"] = "auto"
		properties["ipv6.never-default"] = "no"
		if config.PrefixHint != "" {
			properties["ipv6.dhcp-pd-hint"] = config.PrefixHint
		}
	case domain.IPv6WANStatic:
		properties["ipv6.method"] = "manual"
		properties["ipv6.addresses"] = config.StaticPrefix
		properties["ipv6.never-default"] = "no"
	default:
		properties["ipv6.method"] = "disabled"
	}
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
