package service

import (
	"context"
	"testing"

	"routeforge/internal/domain"
)

type zoneInterfaceStub struct {
	config domain.ConfigSnapshot
	views  []domain.InterfaceView
}

func (s zoneInterfaceStub) List(context.Context) (domain.ConfigSnapshot, []domain.InterfaceView, error) {
	return s.config, s.views, nil
}

type zoneDockerStub struct{ inventory domain.DockerInventory }

func (s zoneDockerStub) List(context.Context) (domain.DockerInventory, error) {
	return s.inventory, nil
}

func TestZoneServiceBuildsBuiltinZonesAndDefaultDenyMatrix(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	config := domain.ConfigSnapshot{Generation: 9, LAN: settings.LAN, Interfaces: []domain.ManagedInterface{{
		ID: "wan-1", DisplayName: "Primary WAN", Purpose: domain.PurposeWAN,
	}}}
	inventory := domain.DockerInventory{Available: true, Networks: []domain.DockerNetwork{
		{ID: "bridge-id", Name: "app", Driver: "bridge", InterfaceName: "br-0123456789ab", IPv4Subnets: []string{"172.20.0.0/16"}},
		{ID: "host-id", Name: "host", Driver: "host"},
	}}
	views := []domain.InterfaceView{{ObservedInterface: domain.ObservedInterface{IfName: "enp1s0"}, Managed: &config.Interfaces[0], BindingState: "managed"}}
	overview, err := NewZoneService(zoneInterfaceStub{config, views}, zoneDockerStub{inventory}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overview.Generation != 9 || len(overview.Zones) != 4 || len(overview.ForwardPolicies) != 12 {
		t.Fatalf("overview = %#v", overview)
	}
	if len(overview.Zones[2].Members) != 1 || overview.Zones[2].Members[0].InterfaceName != "br-0123456789ab" {
		t.Fatalf("Docker zone = %#v", overview.Zones[2])
	}
	if len(overview.Zones[3].Members) != 1 || overview.Zones[3].Members[0].InterfaceName != "enp1s0" {
		t.Fatalf("WAN zone = %#v", overview.Zones[3])
	}
	if overview.Zones[0].InputPolicy != domain.ZoneInputAccept {
		t.Fatalf("LAN input policy = %q, want accept", overview.Zones[0].InputPolicy)
	}
	assertZonePolicy(t, overview.ForwardPolicies, domain.ZoneWAN, domain.ZoneDocker, domain.ZoneActionDrop)
	assertZonePolicy(t, overview.ForwardPolicies, domain.ZoneDocker, domain.ZoneLAN, domain.ZoneActionDrop)
	assertZonePolicy(t, overview.ForwardPolicies, domain.ZoneLAN, domain.ZoneDocker, domain.ZoneActionAccept)
	if overview.Ownership.DockerMode != "observe_only" || len(overview.Ownership.OwnedTables) != 2 {
		t.Fatalf("ownership = %#v", overview.Ownership)
	}
}

func TestZoneServiceDoesNotUseMembersFromUnavailableDockerInventory(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	config := domain.ConfigSnapshot{LAN: settings.LAN}
	inventory := domain.DockerInventory{Available: false, Diagnostic: "unavailable", Networks: []domain.DockerNetwork{{
		ID: "stale", Name: "stale", Driver: "bridge", InterfaceName: "docker0",
	}}}
	overview, err := NewZoneService(zoneInterfaceStub{config: config}, zoneDockerStub{inventory}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overview.DockerAvailable || len(overview.Zones[2].Members) != 0 {
		t.Fatalf("Docker zone = %#v", overview.Zones[2])
	}
}

func assertZonePolicy(t *testing.T, policies []domain.ZoneForwardPolicy, source, destination domain.ZoneID, action domain.ZoneAction) {
	t.Helper()
	for _, policy := range policies {
		if policy.Source == source && policy.Destination == destination && policy.Action == action {
			return
		}
	}
	t.Fatalf("missing policy %s -> %s = %s", source, destination, action)
}
