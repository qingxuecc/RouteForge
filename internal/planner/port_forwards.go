package planner

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

func validatePortForwards(diagnostics *[]Diagnostic, config domain.ConfigSnapshot) {
	wanIDs := make(map[string]bool)
	for _, item := range config.Interfaces {
		if item.Purpose == domain.PurposeWAN {
			wanIDs[item.ID] = true
		}
	}
	lan, lanErr := netip.ParsePrefix(config.LAN.CIDR)
	seen := make(map[string]string)
	for index, item := range config.PortForwards {
		path := fmt.Sprintf("portForwards.%d", index)
		if item.ID != "" {
			path = "portForwards." + item.ID
		}
		if strings.TrimSpace(item.Name) == "" || len(strings.TrimSpace(item.Name)) > 80 {
			*diagnostics = append(*diagnostics, errorAt(path+".name", "invalid_port_forward_name", "port forward name must contain 1-80 characters"))
		}
		if !item.Protocol.Valid() {
			*diagnostics = append(*diagnostics, errorAt(path+".protocol", "invalid_port_forward_protocol", "port forward protocol must be tcp or udp"))
		}
		if item.ExternalPort == 0 || item.TargetPort == 0 {
			*diagnostics = append(*diagnostics, errorAt(path, "invalid_port_forward_port", "external and target ports must be between 1 and 65535"))
		}
		if !wanIDs[item.WANInterfaceID] {
			*diagnostics = append(*diagnostics, errorAt(path+".wanInterfaceId", "invalid_port_forward_wan", "port forward must reference the configured WAN interface"))
		}
		if item.TargetZone != domain.ZoneLAN && item.TargetZone != domain.ZoneDocker {
			*diagnostics = append(*diagnostics, errorAt(path+".targetZone", "invalid_port_forward_zone", "port forward target Zone must be lan or docker"))
		}
		key := fmt.Sprintf("%s|%s|%d", item.WANInterfaceID, item.Protocol, item.ExternalPort)
		if previous := seen[key]; previous != "" {
			*diagnostics = append(*diagnostics, errorAt(path+".externalPort", "duplicate_port_forward", "WAN protocol and external port overlap with "+previous))
		} else {
			seen[key] = path
		}
		target, err := netip.ParseAddr(item.TargetIP)
		if err != nil || !target.Is4() {
			*diagnostics = append(*diagnostics, errorAt(path+".targetIp", "invalid_port_forward_target", "port forward target must be an IPv4 address"))
		} else if item.TargetZone == domain.ZoneLAN && (lanErr != nil || !lan.Contains(target) || target == lan.Addr()) {
			*diagnostics = append(*diagnostics, errorAt(path+".targetIp", "port_forward_target_outside_lan", "LAN port forward target must be a client address inside the LAN CIDR"))
		}
		*diagnostics = append(*diagnostics, Diagnostic{
			Severity: SeverityWarning, Code: "wan_port_exposure", Path: path,
			Message: fmt.Sprintf("%s exposes WAN %s/%d to %s %s:%d", item.Name, item.Protocol, item.ExternalPort, item.TargetZone, item.TargetIP, item.TargetPort),
		})
	}
}

func planPortForwards(items []domain.PortForward) []PlanStep {
	ordered := append([]domain.PortForward(nil), items...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Protocol != ordered[j].Protocol {
			return ordered[i].Protocol < ordered[j].Protocol
		}
		if ordered[i].ExternalPort != ordered[j].ExternalPort {
			return ordered[i].ExternalPort < ordered[j].ExternalPort
		}
		return ordered[i].ID < ordered[j].ID
	})
	steps := make([]PlanStep, 0, len(ordered))
	for _, item := range ordered {
		steps = append(steps, PlanStep{
			ID: "firewall.port-forward." + item.ID, Kind: "nftables", Risk: "high", Reversible: true,
			Summary:     fmt.Sprintf("Forward WAN %s/%d to %s %s:%d", item.Protocol, item.ExternalPort, item.TargetZone, item.TargetIP, item.TargetPort),
			ResourceIDs: []string{item.ID, item.WANInterfaceID},
		})
	}
	return steps
}
