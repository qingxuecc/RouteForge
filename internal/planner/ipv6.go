package planner

import "routeforge/internal/domain"

func planIPv6(config domain.IPv6Config) []PlanStep {
	if config.WAN.Mode == "" || config.WAN.Mode == domain.IPv6WANDisabled {
		return nil
	}
	return []PlanStep{
		{ID: "network.ipv6.wan", Kind: "networkmanager", Summary: "Configure WAN IPv6 mode " + string(config.WAN.Mode), Risk: "high", Reversible: true},
		{ID: "network.ipv6.ra", Kind: "dnsmasq", Summary: "Render managed IPv6 RA and DHCPv6 scopes", Risk: "medium", Reversible: true},
		{ID: "firewall.ipv6", Kind: "nftables", Summary: "Apply dual-stack policy while preserving required ICMPv6", Risk: "high", Reversible: true},
	}
}
