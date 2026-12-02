package service

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

func buildBridgeCandidates(snapshot domain.ConfigSnapshot, bridges []domain.ObservedBridge) []domain.BridgeCandidate {
	segmentsByBridge := make(map[string]domain.NetworkSegment, len(snapshot.Segments))
	managedByMAC := make(map[string]domain.ManagedInterface, len(snapshot.Interfaces))
	attached := make(map[string]string)
	usedIDs := make(map[string]bool, len(snapshot.Segments))
	for _, segment := range snapshot.Segments {
		segmentsByBridge[segment.BridgeName] = segment
		usedIDs[segment.ID] = true
		for _, attachment := range segment.Attachments {
			attached[attachment.InterfaceID] = segment.ID
		}
	}
	for _, item := range snapshot.Interfaces {
		managedByMAC[strings.ToLower(item.PermanentMAC)] = item
	}
	result := make([]domain.BridgeCandidate, 0, len(bridges))
	for _, bridge := range bridges {
		candidate := newBridgeCandidate(bridge, segmentsByBridge[bridge.IfName], usedIDs)
		inspectBridgeAddresses(&candidate)
		inspectBridgeConnections(&candidate)
		inspectBridgePorts(&candidate, managedByMAC, attached)
		markPendingTakeover(&candidate)
		candidate.Adoptable = candidate.Ownership == domain.BridgeOwnershipExternal && !hasBridgeErrors(candidate.Conflicts)
		result = append(result, candidate)
	}
	return result
}

func markPendingTakeover(candidate *domain.BridgeCandidate) {
	if candidate.Ownership != domain.BridgeOwnershipExternal || candidate.ConfiguredSegmentID == "" || len(candidate.TakeoverConnectionIDs) == 0 {
		return
	}
	authorized := make(map[string]bool, len(candidate.SuggestedSegment.TakeoverConnectionIDs))
	for _, id := range candidate.SuggestedSegment.TakeoverConnectionIDs {
		authorized[id] = true
	}
	for _, id := range candidate.TakeoverConnectionIDs {
		if !authorized[id] {
			return
		}
	}
	candidate.Ownership = domain.BridgeOwnershipPendingTakeover
}

func newBridgeCandidate(bridge domain.ObservedBridge, configured domain.NetworkSegment, usedIDs map[string]bool) domain.BridgeCandidate {
	candidate := domain.BridgeCandidate{Observed: bridge, Ownership: domain.BridgeOwnershipExternal, Conflicts: []domain.BridgeConflict{}}
	if configured.ID != "" {
		candidate.ConfiguredSegmentID = configured.ID
		candidate.SuggestedSegment = configured
		return candidate
	}
	id := availableSegmentID(bridge.IfName, usedIDs)
	kind := domain.SegmentGuest
	if bridge.IfName == "br-lan" && !usedIDs["lan"] {
		id, kind = "lan", domain.SegmentLAN
	}
	candidate.SuggestedSegment = domain.NetworkSegment{
		ID: id, Name: bridge.IfName, Kind: kind, BridgeName: bridge.IfName,
		DHCP: domain.DHCPConfig{Enabled: false, Lease: "12h", Domain: id, UpstreamDNS: []string{}},
	}
	return candidate
}

func inspectBridgeAddresses(candidate *domain.BridgeCandidate) {
	ipv4 := bridgeIPv4Addresses(candidate.Observed.Addresses)
	switch len(ipv4) {
	case 0:
		candidate.Conflicts = append(candidate.Conflicts, bridgeWarning("missing_bridge_ipv4", candidate.Observed.IfName, "未检测到 LAN IPv4 地址，接管前必须填写地址"))
	case 1:
		candidate.SuggestedSegment.IPv4CIDR = ipv4[0]
	default:
		candidate.Conflicts = append(candidate.Conflicts, bridgeError("multiple_bridge_ipv4", candidate.Observed.IfName, "网桥存在多个 IPv4 地址，无法自动选择 LAN 地址"))
	}
}

func inspectBridgeConnections(candidate *domain.BridgeCandidate) {
	bridge := candidate.Observed
	expectedID := "routeforge:bridge:" + bridge.IfName
	hasRouteForgeProfile := false
	hasExternalBridgeProfile := false
	for _, connection := range bridge.Connections {
		if connection.ID == expectedID {
			hasRouteForgeProfile = true
			continue
		}
		if strings.HasPrefix(connection.ID, "routeforge:") {
			if strings.HasPrefix(connection.ID, "routeforge:port:") || strings.HasPrefix(connection.ID, "routeforge:vlan:") {
				continue
			}
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("orphan_routeforge_profile", connection.ID, "检测到不属于当前网桥对象的 RouteForge 连接配置"))
			continue
		}
		candidate.TakeoverConnectionIDs = append(candidate.TakeoverConnectionIDs, connection.ID)
		if !connection.SnapshotEligible {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("unsafe_networkmanager_profile_path", connection.ID, "连接配置不在允许的 NetworkManager keyfile 目录中，无法安全快照"))
		}
		if connection.Type == "vlan" {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("unsupported_vlan_port_import", connection.ID, "现有 VLAN 端口需要先解除连接，再通过网段的 Tagged VLAN 配置添加"))
		} else if connection.Device != bridge.IfName && connection.Type != "ethernet" && connection.Type != "bridge-slave" {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("unsupported_bridge_port_type", connection.ID, "仅支持反向导入以太网物理端口；bond、team 或其他虚拟端口需重新配置"))
		}
		if connection.Type == "bridge" && (connection.Device == bridge.IfName || connection.ID == bridge.IfName) {
			hasExternalBridgeProfile = true
		}
	}
	sort.Strings(candidate.TakeoverConnectionIDs)
	switch {
	case hasRouteForgeProfile:
		candidate.Ownership = domain.BridgeOwnershipRouteForge
		if len(candidate.TakeoverConnectionIDs) > 0 {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("external_profile_on_managed_bridge", bridge.IfName, "RouteForge 网桥资源仍被外部 NetworkManager 配置占用"))
		}
	case !hasExternalBridgeProfile:
		candidate.Conflicts = append(candidate.Conflicts, bridgeError("bridge_not_managed_by_networkmanager", bridge.IfName, "未找到可快照的 NetworkManager 网桥配置，不能安全接管"))
	case len(candidate.TakeoverConnectionIDs) > 0:
		candidate.Conflicts = append(candidate.Conflicts, bridgeWarning("networkmanager_profiles_will_be_replaced", bridge.IfName, "应用 ChangeSet 时将替换关联的 NetworkManager 配置，回滚会恢复原配置"))
	}
}

func inspectBridgePorts(candidate *domain.BridgeCandidate, managedByMAC map[string]domain.ManagedInterface, attached map[string]string) {
	for _, port := range candidate.Observed.Ports {
		if port.MAC == "" {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("unstable_bridge_port", port.IfName, "网桥端口缺少稳定 MAC 地址"))
			continue
		}
		managed, exists := managedByMAC[strings.ToLower(port.MAC)]
		if !exists {
			continue
		}
		if managed.Purpose != domain.PurposeSegmentPort && managed.Purpose != domain.PurposeLANPort {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("bridge_port_purpose_conflict", port.IfName, "网桥端口已被用于其他用途"))
		}
		if segmentID := attached[managed.ID]; segmentID != "" && segmentID != candidate.ConfiguredSegmentID {
			candidate.Conflicts = append(candidate.Conflicts, bridgeError("bridge_port_attachment_conflict", port.IfName, "网桥端口已连接到其他网段 "+segmentID))
		}
	}
}

var nonSegmentID = regexp.MustCompile(`[^a-z0-9-]+`)
var bridgeSegmentID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

func availableSegmentID(ifname string, used map[string]bool) string {
	base := strings.Trim(strings.TrimPrefix(strings.ToLower(ifname), "br-"), "-")
	base = strings.Trim(nonSegmentID.ReplaceAllString(base, "-"), "-")
	if base == "" || !bridgeSegmentID.MatchString(base) {
		base = "bridge"
	}
	if !used[base] {
		return base
	}
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s-%d", base, suffix)
		if len(candidate) <= 32 && !used[candidate] {
			return candidate
		}
	}
}

func bridgeIPv4Addresses(addresses []string) []string {
	result := make([]string, 0)
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address)
		if err == nil && prefix.Addr().Is4() {
			result = append(result, prefix.String())
		}
	}
	sort.Strings(result)
	return result
}

func bridgeWarning(code, resource, message string) domain.BridgeConflict {
	return domain.BridgeConflict{Severity: domain.BridgeConflictWarning, Code: code, Resource: resource, Message: message}
}

func bridgeError(code, resource, message string) domain.BridgeConflict {
	return domain.BridgeConflict{Severity: domain.BridgeConflictError, Code: code, Resource: resource, Message: message}
}

func hasBridgeErrors(conflicts []domain.BridgeConflict) bool {
	for _, conflict := range conflicts {
		if conflict.Severity == domain.BridgeConflictError {
			return true
		}
	}
	return false
}
