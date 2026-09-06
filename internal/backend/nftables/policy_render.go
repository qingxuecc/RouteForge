package nftables

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

type markAssignment struct {
	Mark   int
	Uplink domain.Uplink
}

func renderPolicyTable(input RenderInput, segments []domain.NetworkSegment) string {
	assignments := policyAssignments(input.Uplinks)
	marks := make(map[string]int, len(assignments))
	for _, assignment := range assignments {
		marks[assignment.Uplink.ID] = assignment.Mark
	}
	groups := make(map[string]domain.WANGroup, len(input.WANGroups))
	var mapDefinitions strings.Builder
	for _, group := range input.WANGroups {
		groups[group.ID] = group
		mapDefinitions.WriteString(renderGroupMap(group, marks, nil))
	}
	policies := append([]domain.RoutingPolicy(nil), input.RoutingPolicies...)
	sort.Slice(policies, func(i, j int) bool { return policies[i].Priority < policies[j].Priority })
	segmentIfNames := map[string]string{}
	for _, segment := range segments {
		segmentIfNames[segment.ID] = segment.BridgeName
	}
	var prerouting, output strings.Builder
	prerouting.WriteString("    ct state established,related ct mark != 0 meta mark set ct mark return\n")
	output.WriteString("    ct state established,related ct mark != 0 meta mark set ct mark return\n")
	for _, policy := range policies {
		if !policy.Enabled {
			continue
		}
		action := policyMarkAction(policy, groups, marks)
		if action == "" {
			continue
		}
		match := policyMatch(policy)
		prerouting.WriteString(fmt.Sprintf("    %s %s ct mark set meta mark return comment %q\n", match, action, "routeforge:routing-policy:"+policy.ID))
		output.WriteString(fmt.Sprintf("    %s %s ct mark set meta mark return comment %q\n", match, action, "routeforge:routing-policy:"+policy.ID))
	}
	for _, policy := range input.QoSPolicies {
		if !policy.Enabled {
			continue
		}
		for _, class := range policy.Classification {
			prerouting.WriteString(renderQoSClass(class, segmentIfNames))
		}
	}
	return fmt.Sprintf(`table inet routeforge_policy {
  set delegated_prefixes { type ipv6_addr; flags interval; }
%s
  chain prerouting {
    type filter hook prerouting priority mangle - 10;
%s  }
  chain output {
    type route hook output priority mangle - 10;
%s  }
}
`, mapDefinitions.String(), prerouting.String(), output.String())
}

func policyAssignments(uplinks []domain.Uplink) []markAssignment {
	ordered := append([]domain.Uplink(nil), uplinks...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	result := make([]markAssignment, 0, len(ordered))
	for _, uplink := range ordered {
		if uplink.Enabled {
			result = append(result, markAssignment{Mark: 0x10000 + domain.UplinkRoutingSlot(uplink.ID), Uplink: uplink})
		}
	}
	return result
}

func policyMarkAction(policy domain.RoutingPolicy, groups map[string]domain.WANGroup, marks map[string]int) string {
	if mark := marks[policy.UplinkID]; mark != 0 {
		return fmt.Sprintf("meta mark set 0x%x", mark)
	}
	group, exists := groups[policy.WANGroupID]
	if !exists {
		return ""
	}
	return "meta mark set numgen random mod 100 map @" + domain.WANGroupMapName(group.ID)
}

func renderGroupMap(group domain.WANGroup, marks map[string]int, active map[string]bool) string {
	elements := make([]string, 0)
	for _, bucket := range domain.WANGroupBuckets(group, active) {
		if mark := marks[bucket.UplinkID]; mark != 0 {
			elements = append(elements, fmt.Sprintf("%d-%d : 0x%x", bucket.Start, bucket.End, mark))
		}
	}
	declaration := fmt.Sprintf("  map %s { type integer : mark; flags interval;", domain.WANGroupMapName(group.ID))
	if len(elements) > 0 {
		declaration += " elements = { " + strings.Join(elements, ", ") + " };"
	}
	return declaration + " }\n"
}

func policyMatch(policy domain.RoutingPolicy) string {
	parts := []string{"ct state new", "meta mark 0"}
	for _, entry := range []struct{ value, v4, v6 string }{{policy.SourceCIDR, "ip saddr", "ip6 saddr"}, {policy.DestinationCIDR, "ip daddr", "ip6 daddr"}} {
		if entry.value != "" {
			prefix, _ := netip.ParsePrefix(entry.value)
			if prefix.Addr().Is6() {
				parts = append(parts, entry.v6, entry.value)
			} else {
				parts = append(parts, entry.v4, entry.value)
			}
		}
	}
	if policy.Protocol != domain.RoutingAny {
		parts = append(parts, "meta l4proto", string(policy.Protocol))
	}
	if policy.SourcePort != nil {
		parts = append(parts, "th sport", portExpression(*policy.SourcePort))
	}
	if policy.DestinationPort != nil {
		parts = append(parts, "th dport", portExpression(*policy.DestinationPort))
	}
	return strings.Join(parts, " ")
}

func portExpression(value domain.PortRange) string {
	if value.Start == value.End {
		return fmt.Sprint(value.Start)
	}
	return fmt.Sprintf("%d-%d", value.Start, value.End)
}

func renderQoSClass(class domain.QoSClass, segments map[string]string) string {
	match := []string{}
	if name := segments[class.SegmentID]; name != "" {
		match = append(match, "iifname", fmt.Sprintf("%q", name))
	}
	if class.HostCIDR != "" {
		prefix, _ := netip.ParsePrefix(class.HostCIDR)
		if prefix.Addr().Is6() {
			match = append(match, "ip6 saddr", class.HostCIDR)
		} else {
			match = append(match, "ip saddr", class.HostCIDR)
		}
	}
	if class.DSCP == "" {
		return ""
	}
	dscp := strings.ToLower(class.DSCP)
	if len(match) == 0 {
		return fmt.Sprintf("    meta nfproto ipv4 ip dscp %s counter comment %q\n    meta nfproto ipv6 ip6 dscp %s counter comment %q\n", dscp, "routeforge:qos-class:"+class.ID, dscp, "routeforge:qos-class:"+class.ID)
	}
	return fmt.Sprintf("    %s meta nfproto ipv4 ip dscp set %s comment %q\n    %s meta nfproto ipv6 ip6 dscp set %s comment %q\n", strings.Join(match, " "), dscp, "routeforge:qos-class:"+class.ID, strings.Join(match, " "), dscp, "routeforge:qos-class:"+class.ID)
}
