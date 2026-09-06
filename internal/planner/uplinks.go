package planner

import (
	"fmt"
	"sort"

	"routeforge/internal/domain"
)

func planUplinks(uplinks []domain.Uplink) []PlanStep {
	ordered := append([]domain.Uplink(nil), uplinks...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	steps := make([]PlanStep, 0, len(ordered))
	for _, uplink := range ordered {
		if !uplink.Enabled {
			continue
		}
		summary := "Configure Ethernet uplink " + uplink.Name
		if uplink.Type == domain.UplinkPPPoE {
			summary = fmt.Sprintf("Configure PPPoE uplink %s (MTU/MRU %d/%d)", uplink.Name, uplink.MTU, uplink.MRU)
		}
		steps = append(steps, PlanStep{ID: "uplink." + uplink.ID, Kind: "networkmanager", Summary: summary, Risk: "high", ResourceIDs: []string{uplink.ID, uplink.InterfaceID}, Reversible: true})
	}
	return steps
}
