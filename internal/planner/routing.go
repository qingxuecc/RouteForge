package planner

import (
	"fmt"
	"net/netip"
	"sort"

	"routeforge/internal/domain"
)

func validateRouting(config domain.ConfigSnapshot) []Diagnostic {
	var result []Diagnostic
	uplinks := make(map[string]bool, len(config.Uplinks))
	slots := map[int]string{}
	for _, uplink := range config.Uplinks {
		if uplink.Enabled {
			uplinks[uplink.ID] = true
			slot := domain.UplinkRoutingSlot(uplink.ID)
			if previous := slots[slot]; previous != "" && previous != uplink.ID {
				result = append(result, errorAt("uplinks."+uplink.ID, "routing_slot_collision", "uplink IDs collide in the managed routing slot space"))
			}
			slots[slot] = uplink.ID
		}
	}
	groups := make(map[string]bool, len(config.WANGroups))
	for _, group := range config.WANGroups {
		groups[group.ID] = true
		if !group.Mode.Valid() || len(group.Members) == 0 {
			result = append(result, errorAt("wanGroups."+group.ID, "invalid_wan_group", "WAN group requires a valid mode and members"))
			continue
		}
		seen := map[string]bool{}
		for _, member := range group.Members {
			if !uplinks[member.UplinkID] || seen[member.UplinkID] || member.Weight < 1 || member.Weight > 100 {
				result = append(result, errorAt("wanGroups."+group.ID, "invalid_wan_member", "WAN group members must reference unique enabled uplinks with weight 1-100"))
				break
			}
			seen[member.UplinkID] = true
		}
	}
	priorities := map[int]bool{}
	for _, policy := range config.RoutingPolicies {
		path := "routingPolicies." + policy.ID
		if !policy.Enabled {
			continue
		}
		if !policy.Protocol.Valid() || priorities[policy.Priority] || policy.Priority < 1 || policy.Priority > 32765 {
			result = append(result, errorAt(path, "invalid_policy_priority", "enabled policy priorities must be unique and between 1 and 32765"))
		}
		priorities[policy.Priority] = true
		for _, value := range []string{policy.SourceCIDR, policy.DestinationCIDR} {
			if value != "" {
				if _, err := netip.ParsePrefix(value); err != nil {
					result = append(result, errorAt(path, "invalid_policy_cidr", "policy CIDR is invalid"))
				}
			}
		}
		if (policy.UplinkID == "") == (policy.WANGroupID == "") || (policy.UplinkID != "" && !uplinks[policy.UplinkID]) || (policy.WANGroupID != "" && !groups[policy.WANGroupID]) {
			result = append(result, errorAt(path, "invalid_policy_target", "policy must select one existing uplink or WAN group"))
		}
	}
	return result
}

func planRouting(groups []domain.WANGroup, policies []domain.RoutingPolicy) []PlanStep {
	if len(groups) == 0 && len(policies) == 0 {
		return nil
	}
	resources := make([]string, 0, len(groups)+len(policies))
	for _, group := range groups {
		resources = append(resources, "wan-group:"+group.ID)
	}
	for _, policy := range policies {
		if policy.Enabled {
			resources = append(resources, "routing-policy:"+policy.ID)
		}
	}
	sort.Strings(resources)
	return []PlanStep{{ID: "routing.policy", Kind: "policy-routing", Summary: fmt.Sprintf("Install managed policy-routing slots for %d WAN groups and %d policies", len(groups), len(policies)), Risk: "high", ResourceIDs: resources, Reversible: true}}
}
