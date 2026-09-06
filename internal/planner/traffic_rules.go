package planner

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

func validateTrafficRules(config domain.ConfigSnapshot) []Diagnostic {
	var diagnostics []Diagnostic
	for index, item := range config.TrafficRules {
		path := fmt.Sprintf("trafficRules.%d", index)
		if item.ID != "" {
			path = "trafficRules." + item.ID
		}
		if strings.TrimSpace(item.Name) == "" || len(strings.TrimSpace(item.Name)) > 80 {
			diagnostics = append(diagnostics, errorAt(path+".name", "invalid_traffic_rule_name", "traffic rule name must contain 1-80 characters"))
		}
		if item.Priority < 1 || item.Priority > 9999 {
			diagnostics = append(diagnostics, errorAt(path+".priority", "invalid_traffic_rule_priority", "traffic rule priority must be between 1 and 9999"))
		}
		if !item.Family.Valid() || !item.Protocol.Valid() || !item.Action.Valid() {
			diagnostics = append(diagnostics, errorAt(path, "invalid_traffic_rule_selector", "traffic rule family, protocol, or action is invalid"))
		}
		if !plannerTrafficSourceZone(item.SourceZone) || !plannerTrafficDestinationZone(item.DestinationZone) {
			diagnostics = append(diagnostics, errorAt(path, "invalid_traffic_rule_zone", "traffic rule source or destination Zone is invalid"))
		}
		if (item.Protocol == domain.TrafficProtocolAny || item.Protocol == domain.TrafficProtocolICMP) && (item.SourcePort != 0 || item.DestinationPort != 0) {
			diagnostics = append(diagnostics, errorAt(path, "invalid_traffic_rule_port", "ports are supported only for TCP and UDP traffic rules"))
		}
		sourceFamily, sourceErr := plannerTrafficCIDR(item.SourceCIDR, item.Family)
		destinationFamily, destinationErr := plannerTrafficCIDR(item.DestinationCIDR, item.Family)
		if sourceErr != nil || destinationErr != nil || (item.Family == domain.TrafficFamilyAny && sourceFamily != "" && destinationFamily != "" && sourceFamily != destinationFamily) {
			diagnostics = append(diagnostics, errorAt(path, "invalid_traffic_rule_cidr", "traffic rule CIDRs must be valid and match the selected address family"))
		}
		if item.Enabled && item.SourceZone == domain.ZoneWAN && item.Action == domain.TrafficActionAccept {
			diagnostics = append(diagnostics, Diagnostic{Severity: SeverityWarning, Code: "wan_traffic_rule_exposure", Path: path, Message: item.Name + " accepts new traffic from WAN"})
		}
	}
	return diagnostics
}

func planTrafficRules(items []domain.TrafficRule) []PlanStep {
	ordered := append([]domain.TrafficRule(nil), items...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Priority != ordered[j].Priority {
			return ordered[i].Priority < ordered[j].Priority
		}
		return ordered[i].ID < ordered[j].ID
	})
	steps := make([]PlanStep, 0, len(ordered))
	for _, item := range ordered {
		if !item.Enabled {
			continue
		}
		steps = append(steps, PlanStep{
			ID: "firewall.traffic-rule." + item.ID, Kind: "nftables", Risk: trafficRuleRisk(item), Reversible: true,
			Summary:     fmt.Sprintf("Apply %s traffic rule %s from %s to %s", item.Action, item.Name, item.SourceZone, item.DestinationZone),
			ResourceIDs: []string{item.ID, "zone:" + string(item.SourceZone), "zone:" + string(item.DestinationZone)},
		})
	}
	return steps
}

func trafficRuleRisk(item domain.TrafficRule) string {
	if item.SourceZone == domain.ZoneWAN && item.Action == domain.TrafficActionAccept {
		return "high"
	}
	return "medium"
}

func plannerTrafficSourceZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneLAN || zone == domain.ZoneGuest || zone == domain.ZoneDocker || zone == domain.ZoneWAN || zone == domain.ZoneVPN
}

func plannerTrafficDestinationZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneDevice || plannerTrafficSourceZone(zone)
}

func plannerTrafficCIDR(value string, family domain.TrafficRuleFamily) (domain.TrafficRuleFamily, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	actual := domain.TrafficFamilyIPv6
	if prefix.Addr().Is4() {
		actual = domain.TrafficFamilyIPv4
	}
	if family != domain.TrafficFamilyAny && family != actual {
		return "", fmt.Errorf("address family mismatch")
	}
	return actual, nil
}
