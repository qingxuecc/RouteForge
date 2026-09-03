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

func TestValidateAndPlanCreatesM2Steps(t *testing.T) {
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

func assertDiagnostic(t *testing.T, result Result, code string) {
	t.Helper()
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == code {
			return
		}
	}
	t.Fatalf("diagnostics = %#v, want %q", result.Diagnostics, code)
}
