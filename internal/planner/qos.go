package planner

import (
	"fmt"
	"sort"

	"routeforge/internal/domain"
)

func validateQoS(config domain.ConfigSnapshot) []Diagnostic {
	uplinks := map[string]bool{}
	for _, uplink := range config.Uplinks {
		if uplink.Enabled {
			uplinks[uplink.ID] = true
		}
	}
	seen := map[string]bool{}
	var result []Diagnostic
	for _, policy := range config.QoSPolicies {
		path := "qosPolicies." + policy.ID
		if !policy.Enabled {
			continue
		}
		if !uplinks[policy.UplinkID] || seen[policy.UplinkID] {
			result = append(result, errorAt(path, "invalid_qos_uplink", "each enabled QoS policy requires a unique enabled uplink"))
		}
		seen[policy.UplinkID] = true
		if policy.UploadKbit < 64 || policy.DownloadKbit < 64 || !policy.Diffserv.Valid() {
			result = append(result, errorAt(path, "invalid_cake_settings", "CAKE bandwidth and diffserv settings are invalid"))
		}
	}
	return result
}

func planQoS(policies []domain.QoSPolicy) []PlanStep {
	ordered := append([]domain.QoSPolicy(nil), policies...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	result := make([]PlanStep, 0, len(ordered))
	for _, policy := range ordered {
		if !policy.Enabled {
			continue
		}
		result = append(result, PlanStep{ID: "qos." + policy.ID, Kind: "tc-cake", Summary: fmt.Sprintf("Shape %s at %d/%d kbit/s with %s", policy.Name, policy.UploadKbit, policy.DownloadKbit, policy.Diffserv), Risk: "high", ResourceIDs: []string{policy.UplinkID}, Reversible: true})
	}
	return result
}
