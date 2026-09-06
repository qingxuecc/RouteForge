package planner

import (
	"sort"

	"routeforge/internal/domain"
)

func planWireGuard(tunnels []domain.WireGuardTunnel) []PlanStep {
	ordered := append([]domain.WireGuardTunnel(nil), tunnels...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	steps := make([]PlanStep, 0, len(ordered))
	for _, tunnel := range ordered {
		steps = append(steps, PlanStep{
			ID: "wireguard.tunnel." + tunnel.ID, Kind: "networkmanager",
			Summary: "Create or update WireGuard tunnel " + tunnel.Name,
			Risk:    "high", ResourceIDs: []string{"wireguard:" + tunnel.ID}, Reversible: true,
		})
	}
	return steps
}
