package nftables

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

func renderTrafficRules(items []domain.TrafficRule, members map[domain.ZoneID][]string) (string, string, error) {
	ordered := append([]domain.TrafficRule(nil), items...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Priority != ordered[j].Priority {
			return ordered[i].Priority < ordered[j].Priority
		}
		return ordered[i].ID < ordered[j].ID
	})
	var inputRules, forwardRules strings.Builder
	for _, item := range ordered {
		if !item.Enabled {
			continue
		}
		if err := validateRenderableTrafficRule(item); err != nil {
			return "", "", fmt.Errorf("traffic rule %q: %w", item.ID, err)
		}
		source := uniqueSorted(members[item.SourceZone])
		if len(source) == 0 {
			return "", "", fmt.Errorf("traffic rule %q source Zone %s has no active members", item.ID, item.SourceZone)
		}
		var destination []string
		if item.DestinationZone != domain.ZoneDevice {
			destination = uniqueSorted(members[item.DestinationZone])
			if len(destination) == 0 {
				return "", "", fmt.Errorf("traffic rule %q destination Zone %s has no active members", item.ID, item.DestinationZone)
			}
		}
		families, err := trafficRuleFamilies(item)
		if err != nil {
			return "", "", fmt.Errorf("traffic rule %q: %w", item.ID, err)
		}
		for _, family := range families {
			rule := renderTrafficRule(item, family, source, destination)
			if item.DestinationZone == domain.ZoneDevice {
				inputRules.WriteString(rule)
			} else {
				forwardRules.WriteString(rule)
			}
		}
	}
	return inputRules.String(), forwardRules.String(), nil
}

func validateRenderableTrafficRule(item domain.TrafficRule) error {
	if item.ID == "" || item.Priority < 1 || item.Priority > 9999 || !item.Family.Valid() || !item.Protocol.Valid() || !item.Action.Valid() {
		return fmt.Errorf("invalid identity or selector")
	}
	if !renderTrafficSourceZone(item.SourceZone) || !renderTrafficDestinationZone(item.DestinationZone) {
		return fmt.Errorf("invalid source or destination Zone")
	}
	if (item.Protocol == domain.TrafficProtocolAny || item.Protocol == domain.TrafficProtocolICMP) && (item.SourcePort != 0 || item.DestinationPort != 0) {
		return fmt.Errorf("ports require TCP or UDP")
	}
	return nil
}

func trafficRuleFamilies(item domain.TrafficRule) ([]domain.TrafficRuleFamily, error) {
	if item.Family != domain.TrafficFamilyAny {
		if err := validateTrafficRuleCIDRs(item, item.Family); err != nil {
			return nil, err
		}
		return []domain.TrafficRuleFamily{item.Family}, nil
	}
	derived := domain.TrafficRuleFamily("")
	for _, value := range []string{item.SourceCIDR, item.DestinationCIDR} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR")
		}
		candidate := domain.TrafficFamilyIPv6
		if prefix.Addr().Is4() {
			candidate = domain.TrafficFamilyIPv4
		}
		if derived != "" && derived != candidate {
			return nil, fmt.Errorf("CIDRs use different address families")
		}
		derived = candidate
	}
	if derived != "" {
		return []domain.TrafficRuleFamily{derived}, nil
	}
	if item.Protocol == domain.TrafficProtocolICMP {
		return []domain.TrafficRuleFamily{domain.TrafficFamilyIPv4, domain.TrafficFamilyIPv6}, nil
	}
	return []domain.TrafficRuleFamily{domain.TrafficFamilyAny}, nil
}

func validateTrafficRuleCIDRs(item domain.TrafficRule, family domain.TrafficRuleFamily) error {
	for _, value := range []string{item.SourceCIDR, item.DestinationCIDR} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil || (family == domain.TrafficFamilyIPv4) != prefix.Addr().Is4() {
			return fmt.Errorf("CIDR does not match address family")
		}
	}
	return nil
}

func renderTrafficRule(item domain.TrafficRule, family domain.TrafficRuleFamily, source, destination []string) string {
	parts := []string{"    iifname", nftInterfaceExpression(source)}
	if item.DestinationZone != domain.ZoneDevice {
		parts = append(parts, "oifname", nftInterfaceExpression(destination))
	}
	if family == domain.TrafficFamilyIPv4 {
		parts = append(parts, "meta nfproto ipv4")
	} else if family == domain.TrafficFamilyIPv6 {
		parts = append(parts, "meta nfproto ipv6")
	}
	addressKeyword := "ip"
	if family == domain.TrafficFamilyIPv6 {
		addressKeyword = "ip6"
	}
	if item.SourceCIDR != "" {
		parts = append(parts, addressKeyword, "saddr", strings.TrimSpace(item.SourceCIDR))
	}
	if item.DestinationCIDR != "" {
		parts = append(parts, addressKeyword, "daddr", strings.TrimSpace(item.DestinationCIDR))
	}
	switch item.Protocol {
	case domain.TrafficProtocolTCP, domain.TrafficProtocolUDP:
		protocol := string(item.Protocol)
		if item.SourcePort != 0 {
			parts = append(parts, protocol, "sport", fmt.Sprint(item.SourcePort))
		}
		if item.DestinationPort != 0 {
			parts = append(parts, protocol, "dport", fmt.Sprint(item.DestinationPort))
		}
	case domain.TrafficProtocolICMP:
		if family == domain.TrafficFamilyIPv6 {
			parts = append(parts, "meta l4proto ipv6-icmp")
		} else {
			parts = append(parts, "meta l4proto icmp")
		}
	}
	parts = append(parts, string(item.Action), "comment", fmt.Sprintf("%q", "routeforge:traffic-rule:"+item.ID))
	return strings.Join(parts, " ") + "\n"
}

func renderTrafficSourceZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneLAN || zone == domain.ZoneGuest || zone == domain.ZoneDocker || zone == domain.ZoneWAN || zone == domain.ZoneVPN
}

func renderTrafficDestinationZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneDevice || renderTrafficSourceZone(zone)
}
