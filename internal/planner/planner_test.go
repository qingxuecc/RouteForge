package planner

import (
	"testing"

	"routeforge/internal/domain"
)

func TestValidateAndPlanRejectsWANAsBridgePort(t *testing.T) {
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}
	config := domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan}, LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24", PortInterfaceIDs: []string{"wan-1"}}, DHCP: domain.DefaultNetworkSettings().DHCP}
	result := ValidateAndPlan(config)
	if result.Valid {
		t.Fatal("expected invalid plan")
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == "wan_in_bridge" {
			return
		}
	}
	t.Fatal("expected wan_in_bridge diagnostic")
}

func TestValidateAndPlanCreatesExpectedSteps(t *testing.T) {
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}
	lan := domain.ManagedInterface{ID: "lan-1", Purpose: domain.PurposeLANPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}}
	settings := domain.DefaultNetworkSettings()
	settings.LAN.PortInterfaceIDs = []string{"lan-1"}
	result := ValidateAndPlan(domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan, lan}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding})
	if !result.Valid {
		t.Fatalf("expected valid plan, got %#v", result.Diagnostics)
	}
	if len(result.Steps) != 6 {
		t.Fatalf("steps = %d, want 6", len(result.Steps))
	}
}

func TestValidateAndPlanRejectsOverlappingWANAndLAN(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4Static, CIDR: "10.10.1.2/24", Gateway: "10.10.1.254"}}
	result := ValidateAndPlan(domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding})
	assertDiagnostic(t, result, "wan_lan_overlap")
}

func TestValidateAndPlanRejectsDHCPRangeContainingRouter(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	settings.DHCP.RangeStart = "10.10.1.1"
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}
	result := ValidateAndPlan(domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding})
	assertDiagnostic(t, result, "dhcp_range_contains_router")
}

func TestValidateAndPlanRejectsNonIPv4Resolvers(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	settings.DHCP.UpstreamDNS = []string{"not-an-address"}
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4Static, CIDR: "192.168.1.2/24", Gateway: "192.168.1.1", DNS: []string{"2001:db8::1"}}}
	result := ValidateAndPlan(domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding})
	assertDiagnostic(t, result, "invalid_wan_dns")
	assertDiagnostic(t, result, "invalid_upstream_dns")
}

func TestValidateAndPlanAddsExplicitPortForwardWarningAndStep(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	settings.LAN.PortInterfaceIDs = []string{"lan-1"}
	config := domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{
			{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}},
			{ID: "lan-1", Purpose: domain.PurposeLANPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}},
		},
		LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
		PortForwards: []domain.PortForward{{
			ID: "forward-1", Name: "HTTPS", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP,
			ExternalPort: 8443, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 443,
		}},
	}
	result := ValidateAndPlan(config)
	if !result.Valid {
		t.Fatalf("diagnostics = %#v", result.Diagnostics)
	}
	assertDiagnostic(t, result, "wan_port_exposure")
	found := false
	for _, step := range result.Steps {
		if step.ID == "firewall.port-forward.forward-1" && step.Risk == "high" {
			found = true
		}
	}
	if !found {
		t.Fatalf("steps = %#v", result.Steps)
	}
}

func TestValidateAndPlanRejectsDuplicateAndOutsideLANPortForwards(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}
	forwards := []domain.PortForward{
		{ID: "one", Name: "one", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8080, TargetZone: domain.ZoneLAN, TargetIP: "192.168.1.2", TargetPort: 80},
		{ID: "two", Name: "two", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8080, TargetZone: domain.ZoneDocker, TargetIP: "172.17.0.2", TargetPort: 80},
	}
	result := ValidateAndPlan(domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{wan}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding, PortForwards: forwards})
	assertDiagnostic(t, result, "duplicate_port_forward")
	assertDiagnostic(t, result, "port_forward_target_outside_lan")
}

func TestValidateAndPlanCreatesTaggedGuestSegment(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	wan := domain.ManagedInterface{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}
	trunk := domain.ManagedInterface{ID: "trunk-1", Purpose: domain.PurposeSegmentPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}}
	config := domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{wan, trunk}, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
		Segments: []domain.NetworkSegment{
			{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24", DHCP: settings.DHCP},
			{ID: "guest", Name: "Guest", Kind: domain.SegmentGuest, BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24", DHCP: domain.DHCPConfig{Enabled: true, RangeStart: "10.20.0.100", RangeEnd: "10.20.0.200", Lease: "4h", Domain: "guest"}, Attachments: []domain.SegmentAttachment{{InterfaceID: "trunk-1", Mode: domain.AttachmentTagged, VLANID: 20}}},
		},
	}
	result := ValidateAndPlan(config)
	if !result.Valid {
		t.Fatalf("diagnostics = %#v", result.Diagnostics)
	}
	for _, want := range []string{"network.segment.guest", "network.vlan.guest.trunk-1.20", "dhcp.segment.guest", "firewall.routeforge"} {
		found := false
		for _, step := range result.Steps {
			found = found || step.ID == want
		}
		if !found {
			t.Fatalf("steps = %#v, missing %q", result.Steps, want)
		}
	}
}

func TestValidateAndPlanIncludesEnabledTrafficRule(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	config := domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{{ID: "wan-1", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}}},
		LAN:        settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
	}
	config.TrafficRules = []domain.TrafficRule{{
		ID: "allow-dns", Name: "Allow DNS", Enabled: true, Priority: 100, Family: domain.TrafficFamilyAny,
		Protocol: domain.TrafficProtocolUDP, SourceZone: domain.ZoneGuest, DestinationZone: domain.ZoneDevice,
		DestinationPort: 53, Action: domain.TrafficActionAccept,
	}}
	result := ValidateAndPlan(config)
	if !result.Valid {
		t.Fatalf("diagnostics=%#v", result.Diagnostics)
	}
	for _, step := range result.Steps {
		if step.ID == "firewall.traffic-rule.allow-dns" {
			return
		}
	}
	t.Fatalf("traffic rule step missing: %#v", result.Steps)
}

func assertDiagnostic(t *testing.T, result Result, code string) {
	t.Helper()
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == code {
			return
		}
	}
	t.Fatalf("diagnostics = %#v, want %q", result.Diagnostics, code)
}
