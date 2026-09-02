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
