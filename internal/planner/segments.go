package planner

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

var segmentID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

func validateSegments(config domain.ConfigSnapshot, interfaces map[string]domain.ManagedInterface, wan *domain.ManagedInterface) []Diagnostic {
	var diagnostics []Diagnostic
	seenID := make(map[string]bool)
	seenBridge := make(map[string]bool)
	seenVLAN := make(map[string]bool)
	seenAccess := make(map[string]bool)
	seenTakeoverConnection := make(map[string]bool)
	prefixes := make([]netip.Prefix, 0, len(config.Segments))
	hasDefaultLAN := false

	for index, segment := range config.Segments {
		path := fmt.Sprintf("segments.%d", index)
		if !segmentID.MatchString(segment.ID) {
			diagnostics = append(diagnostics, errorAt(path+".id", "invalid_segment_id", "segment ID must contain lowercase letters, digits, or hyphens"))
		} else if seenID[segment.ID] {
			diagnostics = append(diagnostics, errorAt(path+".id", "duplicate_segment_id", "segment IDs must be unique"))
		}
		seenID[segment.ID] = true
		if segment.ID == "lan" && segment.Kind == domain.SegmentLAN {
			hasDefaultLAN = true
		}
		if !segment.Kind.Valid() {
			diagnostics = append(diagnostics, errorAt(path+".kind", "invalid_segment_kind", "segment kind must be lan or guest"))
		}
		if !bridgeName.MatchString(segment.BridgeName) || seenBridge[segment.BridgeName] {
			diagnostics = append(diagnostics, errorAt(path+".bridgeName", "invalid_segment_bridge", "bridge name must be valid and unique"))
		}
		seenBridge[segment.BridgeName] = true

		prefix, err := netip.ParsePrefix(segment.IPv4CIDR)
		if err != nil || !prefix.Addr().Is4() || prefix.Bits() > 30 {
			diagnostics = append(diagnostics, errorAt(path+".ipv4Cidr", "invalid_segment_cidr", "segment CIDR must be a usable IPv4 prefix"))
		} else {
			for _, other := range prefixes {
				if prefix.Overlaps(other) {
					diagnostics = append(diagnostics, errorAt(path+".ipv4Cidr", "segment_overlap", "network segments must not overlap"))
					break
				}
			}
			prefixes = append(prefixes, prefix)
			validateDHCP(&diagnostics, segment.DHCP, prefix)
			if wan != nil && wan.IPv4.Method == domain.IPv4Static {
				wanPrefix, parseErr := netip.ParsePrefix(wan.IPv4.CIDR)
				if parseErr == nil && prefix.Overlaps(wanPrefix) {
					diagnostics = append(diagnostics, errorAt(path+".ipv4Cidr", "wan_segment_overlap", "WAN and segment IPv4 subnets must not overlap"))
				}
			}
		}
		diagnostics = append(diagnostics, validateAttachments(path, segment, interfaces, seenVLAN, seenAccess)...)
		for takeoverIndex, connectionID := range segment.TakeoverConnectionIDs {
			takeoverPath := fmt.Sprintf("%s.takeoverConnectionIds.%d", path, takeoverIndex)
			connectionID = strings.TrimSpace(connectionID)
			if connectionID == "" || len(connectionID) > 255 || strings.HasPrefix(connectionID, "routeforge:") {
				diagnostics = append(diagnostics, errorAt(takeoverPath, "invalid_takeover_connection", "takeover connection ID must identify an external NetworkManager profile"))
			} else if seenTakeoverConnection[connectionID] {
				diagnostics = append(diagnostics, errorAt(takeoverPath, "duplicate_takeover_connection", "a NetworkManager profile can be taken over by only one segment"))
			}
			seenTakeoverConnection[connectionID] = true
		}
	}
	if !hasDefaultLAN {
		diagnostics = append(diagnostics, errorAt("segments", "default_lan_required", "the immutable default LAN segment is required"))
	}
	return diagnostics
}

func validateAttachments(path string, segment domain.NetworkSegment, interfaces map[string]domain.ManagedInterface, seenVLAN, seenAccess map[string]bool) []Diagnostic {
	var diagnostics []Diagnostic
	for index, attachment := range segment.Attachments {
		attachmentPath := fmt.Sprintf("%s.attachments.%d", path, index)
		item, exists := interfaces[attachment.InterfaceID]
		if !exists {
			diagnostics = append(diagnostics, errorAt(attachmentPath+".interfaceId", "unknown_segment_port", "attachment interface is not managed"))
		} else if item.Purpose != domain.PurposeSegmentPort && item.Purpose != domain.PurposeLANPort {
			diagnostics = append(diagnostics, errorAt(attachmentPath+".interfaceId", "invalid_segment_port_purpose", "attachment requires segment_port purpose"))
		}
		if !attachment.Mode.Valid() {
			diagnostics = append(diagnostics, errorAt(attachmentPath+".mode", "invalid_attachment_mode", "attachment mode must be access or tagged"))
			continue
		}
		if attachment.Mode == domain.AttachmentAccess {
			if attachment.VLANID != 0 {
				diagnostics = append(diagnostics, errorAt(attachmentPath+".vlanId", "access_vlan_forbidden", "access attachments cannot specify a VLAN ID"))
			}
			if seenAccess[attachment.InterfaceID] {
				diagnostics = append(diagnostics, errorAt(attachmentPath+".interfaceId", "duplicate_access_port", "an interface can be an access port for only one segment"))
			}
			seenAccess[attachment.InterfaceID] = true
			continue
		}
		if attachment.VLANID < 1 || attachment.VLANID > 4094 {
			diagnostics = append(diagnostics, errorAt(attachmentPath+".vlanId", "invalid_vlan_id", "VLAN ID must be between 1 and 4094"))
		}
		key := fmt.Sprintf("%s:%d", attachment.InterfaceID, attachment.VLANID)
		if seenVLAN[key] {
			diagnostics = append(diagnostics, errorAt(attachmentPath+".vlanId", "duplicate_parent_vlan", "VLAN ID must be unique on each parent interface"))
		}
		seenVLAN[key] = true
	}
	return diagnostics
}

func planSegments(config domain.ConfigSnapshot) []PlanStep {
	segments := append([]domain.NetworkSegment(nil), config.Segments...)
	sort.Slice(segments, func(i, j int) bool { return segments[i].ID < segments[j].ID })
	steps := []PlanStep{
		{ID: "network.wan", Kind: "networkmanager", Summary: "Configure managed WAN connection", Risk: "high", Reversible: true},
		{ID: "kernel.ipv4-forward", Kind: "sysctl", Summary: "Set net.ipv4.ip_forward=" + fmt.Sprint(config.Forwarding.Enabled), Risk: "medium", Reversible: true},
		{ID: "firewall.routeforge", Kind: "nftables", Summary: "Apply RouteForge Zone policy and segment masquerade", Risk: "high", ResourceIDs: []string{"zone:lan", "zone:guest", "zone:docker", "zone:wan"}, Reversible: true},
	}
	for _, segment := range segments {
		steps = append(steps, PlanStep{ID: "network.segment." + segment.ID, Kind: "networkmanager", Summary: "Create or update " + string(segment.Kind) + " bridge " + segment.BridgeName, Risk: "high", ResourceIDs: []string{"segment:" + segment.ID}, Reversible: true})
		if len(segment.TakeoverConnectionIDs) > 0 {
			steps = append(steps, PlanStep{ID: "network.segment.takeover." + segment.ID, Kind: "networkmanager", Summary: "Snapshot and replace existing NetworkManager profiles for " + segment.BridgeName, Risk: "high", ResourceIDs: append([]string(nil), segment.TakeoverConnectionIDs...), Reversible: true})
		}
		if segment.DHCP.Enabled {
			steps = append(steps, PlanStep{ID: "dhcp.segment." + segment.ID, Kind: "dnsmasq", Summary: "Render DHCP/DNS for " + segment.Name, Risk: "medium", Reversible: true})
		}
		for _, attachment := range segment.Attachments {
			if attachment.Mode == domain.AttachmentTagged {
				steps = append(steps, PlanStep{ID: fmt.Sprintf("network.vlan.%s.%s.%d", segment.ID, attachment.InterfaceID, attachment.VLANID), Kind: "networkmanager", Summary: "Attach tagged VLAN to " + segment.BridgeName, Risk: "high", ResourceIDs: []string{attachment.InterfaceID}, Reversible: true})
			} else {
				steps = append(steps, PlanStep{ID: "network.access." + segment.ID + "." + attachment.InterfaceID, Kind: "networkmanager", Summary: "Attach access port to " + segment.BridgeName, Risk: "high", ResourceIDs: []string{attachment.InterfaceID}, Reversible: true})
			}
		}
	}
	steps = append(steps, planPortForwards(config.PortForwards)...)
	return steps
}
