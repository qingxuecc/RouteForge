package planner

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"

	"routeforge/internal/domain"
)

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

type Diagnostic struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Path     string   `json:"path"`
	Message  string   `json:"message"`
}

type PlanStep struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Summary     string   `json:"summary"`
	Risk        string   `json:"risk"`
	ResourceIDs []string `json:"resourceIds"`
	Reversible  bool     `json:"reversible"`
}

type Result struct {
	Valid       bool         `json:"valid"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Steps       []PlanStep   `json:"steps"`
}

var bridgeName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

func ValidateAndPlan(config domain.ConfigSnapshot) Result {
	diagnostics := validate(config)
	result := Result{Diagnostics: diagnostics}
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == SeverityError {
			return result
		}
	}
	result.Valid = true
	result.Steps = plan(config)
	result.Steps = append(result.Steps, planWireGuard(config.WireGuardTunnels)...)
	result.Steps = append(result.Steps, planIPv6(config.IPv6)...)
	result.Steps = append(result.Steps, planUplinks(config.Uplinks)...)
	result.Steps = append(result.Steps, planRouting(config.WANGroups, config.RoutingPolicies)...)
	result.Steps = append(result.Steps, planQoS(config.QoSPolicies)...)
	result.Steps = append(result.Steps, planTrafficRules(config.TrafficRules)...)
	return result
}

func validate(config domain.ConfigSnapshot) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	var wan *domain.ManagedInterface
	byID := make(map[string]domain.ManagedInterface, len(config.Interfaces))
	for _, item := range config.Interfaces {
		byID[item.ID] = item
		if item.Purpose == domain.PurposeWAN {
			if wan == nil {
				candidate := item
				wan = &candidate
			}
			if item.IPv4.Method == domain.IPv4Static {
				validateStaticWAN(&diagnostics, item)
			}
		}
	}
	if wan == nil {
		diagnostics = append(diagnostics, errorAt("interfaces", "wan_required", "configure at least one managed WAN interface"))
	}
	if len(config.Segments) > 0 {
		diagnostics = append(diagnostics, validateSegments(config, byID, wan)...)
	} else if !bridgeName.MatchString(config.LAN.BridgeName) {
		diagnostics = append(diagnostics, errorAt("lan.bridgeName", "invalid_bridge_name", "bridge name must be 1-15 letters, digits, dots, underscores, or hyphens"))
	}
	lanPrefix, err := netip.ParsePrefix(config.LAN.CIDR)
	if len(config.Segments) == 0 && (err != nil || !lanPrefix.Addr().Is4()) {
		diagnostics = append(diagnostics, errorAt("lan.cidr", "invalid_lan_cidr", "LAN CIDR must be a valid IPv4 address with prefix"))
	} else if len(config.Segments) == 0 {
		if lanPrefix.Bits() > 30 {
			diagnostics = append(diagnostics, errorAt("lan.cidr", "lan_too_small", "LAN prefix must provide client addresses"))
		}
		validateDHCP(&diagnostics, config.DHCP, lanPrefix)
		if wan != nil && wan.IPv4.Method == domain.IPv4Static {
			wanPrefix, err := netip.ParsePrefix(wan.IPv4.CIDR)
			if err == nil && wanPrefix.Addr().Is4() && lanPrefix.Overlaps(wanPrefix) {
				diagnostics = append(diagnostics, errorAt("interfaces."+wan.ID+".ipv4.cidr", "wan_lan_overlap", "WAN and LAN IPv4 subnets must not overlap"))
			}
		}
	}
	seen := map[string]bool{}
	for _, id := range config.LAN.PortInterfaceIDs {
		if len(config.Segments) > 0 {
			break
		}
		if seen[id] {
			diagnostics = append(diagnostics, errorAt("lan.portInterfaceIds", "duplicate_bridge_port", "a bridge port may only occur once"))
			continue
		}
		seen[id] = true
		item, exists := byID[id]
		if !exists {
			diagnostics = append(diagnostics, errorAt("lan.portInterfaceIds", "unknown_bridge_port", fmt.Sprintf("interface %s is not managed", id)))
			continue
		}
		if item.Purpose == domain.PurposeWAN {
			diagnostics = append(diagnostics, errorAt("lan.portInterfaceIds", "wan_in_bridge", "the WAN interface cannot be a LAN bridge port"))
		}
		if item.Purpose != domain.PurposeLANPort {
			diagnostics = append(diagnostics, errorAt("lan.portInterfaceIds", "invalid_bridge_port_purpose", "bridge ports must have lan_bridge_port purpose"))
		}
	}
	if len(config.LAN.PortInterfaceIDs) == 0 {
		diagnostics = append(diagnostics, Diagnostic{Severity: SeverityWarning, Code: "no_bridge_ports", Path: "lan.portInterfaceIds", Message: "LAN bridge currently has no physical ports"})
	}
	validatePortForwards(&diagnostics, config)
	diagnostics = append(diagnostics, validateTrafficRules(config)...)
	diagnostics = append(diagnostics, validateRouting(config)...)
	diagnostics = append(diagnostics, validateQoS(config)...)
	return diagnostics
}

func validateStaticWAN(diagnostics *[]Diagnostic, item domain.ManagedInterface) {
	prefix, err := netip.ParsePrefix(item.IPv4.CIDR)
	if err != nil || !prefix.Addr().Is4() {
		*diagnostics = append(*diagnostics, errorAt("interfaces."+item.ID+".ipv4.cidr", "invalid_wan_cidr", "static WAN requires an IPv4 CIDR"))
	}
	if gateway, err := netip.ParseAddr(item.IPv4.Gateway); err != nil || !gateway.Is4() {
		*diagnostics = append(*diagnostics, errorAt("interfaces."+item.ID+".ipv4.gateway", "invalid_wan_gateway", "static WAN requires an IPv4 gateway"))
	}
	for _, value := range item.IPv4.DNS {
		if address, err := netip.ParseAddr(value); err != nil || !address.Is4() {
			*diagnostics = append(*diagnostics, errorAt("interfaces."+item.ID+".ipv4.dns", "invalid_wan_dns", "static WAN DNS servers must be IPv4 addresses"))
			break
		}
	}
}

func validateDHCP(diagnostics *[]Diagnostic, dhcp domain.DHCPConfig, lan netip.Prefix) {
	if !dhcp.Enabled {
		return
	}
	start, startErr := netip.ParseAddr(dhcp.RangeStart)
	end, endErr := netip.ParseAddr(dhcp.RangeEnd)
	if startErr != nil || endErr != nil || !start.Is4() || !end.Is4() {
		*diagnostics = append(*diagnostics, errorAt("dhcp", "invalid_dhcp_range", "DHCP range must contain IPv4 start and end addresses"))
		return
	}
	if !lan.Contains(start) || !lan.Contains(end) || start.Compare(end) > 0 {
		*diagnostics = append(*diagnostics, errorAt("dhcp", "dhcp_range_outside_lan", "DHCP range must be ordered and fully inside the LAN CIDR"))
	} else if start.Compare(lan.Addr()) <= 0 && end.Compare(lan.Addr()) >= 0 {
		*diagnostics = append(*diagnostics, errorAt("dhcp", "dhcp_range_contains_router", "DHCP range must not include the LAN router address"))
	}
	if dhcp.Lease == "" {
		*diagnostics = append(*diagnostics, errorAt("dhcp.lease", "lease_required", "DHCP lease duration is required"))
	}
	for _, value := range dhcp.UpstreamDNS {
		if address, err := netip.ParseAddr(value); err != nil || !address.Is4() {
			*diagnostics = append(*diagnostics, errorAt("dhcp.upstreamDns", "invalid_upstream_dns", "upstream DNS servers must be IPv4 addresses"))
			break
		}
	}
}

func plan(config domain.ConfigSnapshot) []PlanStep {
	if len(config.Segments) > 0 {
		return planSegments(config)
	}
	portIDs := append([]string(nil), config.LAN.PortInterfaceIDs...)
	sort.Strings(portIDs)
	steps := []PlanStep{
		{ID: "network.bridge", Kind: "networkmanager", Summary: "Create or update LAN bridge " + config.LAN.BridgeName + " with " + config.LAN.CIDR, Risk: "high", Reversible: true},
		{ID: "network.wan", Kind: "networkmanager", Summary: "Configure managed WAN connection", Risk: "high", Reversible: true},
		{ID: "kernel.ipv4-forward", Kind: "sysctl", Summary: "Set net.ipv4.ip_forward=" + fmt.Sprint(config.Forwarding.Enabled), Risk: "medium", Reversible: true},
		{ID: "firewall.routeforge", Kind: "nftables", Summary: "Apply LAN/Docker/WAN Zone policy and LAN masquerade in RouteForge-owned tables", Risk: "high", ResourceIDs: []string{"zone:lan", "zone:docker", "zone:wan"}, Reversible: true},
	}
	steps = append(steps, planPortForwards(config.PortForwards)...)
	if config.DHCP.Enabled {
		steps = append(steps, PlanStep{ID: "dhcp.dnsmasq", Kind: "dnsmasq", Summary: "Render and reload DHCP/DNS on " + config.LAN.BridgeName, Risk: "medium", Reversible: true})
	}
	for _, id := range portIDs {
		steps = append(steps, PlanStep{ID: "network.bridge-port." + id, Kind: "networkmanager", Summary: "Attach managed interface to LAN bridge", Risk: "high", ResourceIDs: []string{id}, Reversible: true})
	}
	return steps
}

func errorAt(path, code, message string) Diagnostic {
	return Diagnostic{Severity: SeverityError, Path: path, Code: code, Message: message}
}
