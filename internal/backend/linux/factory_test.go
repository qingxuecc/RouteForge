package linux

import (
	"context"
	"testing"

	"routeforge/internal/backend/command"
	"routeforge/internal/domain"
)

type discovererStub struct {
	items []domain.ObservedInterface
}

func (d discovererStub) Interfaces(context.Context) ([]domain.ObservedInterface, error) {
	return d.items, nil
}

type runnerStub struct{}

func (runnerStub) Run(context.Context, string, ...string) ([]byte, error) { return nil, nil }

var _ command.Runner = runnerStub{}

type dockerInventoryStub struct{ inventory domain.DockerInventory }

func (s dockerInventoryStub) List(context.Context) (domain.DockerInventory, error) {
	return s.inventory, nil
}

func TestParticipantFactoryBuildsParticipantsInSafeOrder(t *testing.T) {
	config := validConfig()
	factory := NewParticipantFactory(runnerStub{}, discovererStub{items: []domain.ObservedInterface{
		{IfName: "enp1s0", MAC: "02:00:00:00:00:01"},
		{IfName: "enp2s0", MAC: "02:00:00:00:00:02"},
	}}, Paths{})
	participants, err := factory.Build(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"networkmanager", "policy-routing", "sysctl", "nftables", "dnsmasq"}
	if len(participants) != len(want) {
		t.Fatalf("participants = %d, want %d", len(participants), len(want))
	}
	for index := range want {
		if participants[index].Name() != want[index] {
			t.Fatalf("participant %d = %q, want %q", index, participants[index].Name(), want[index])
		}
	}
}

func TestParticipantFactoryRejectsMissingManagedInterface(t *testing.T) {
	factory := NewParticipantFactory(runnerStub{}, discovererStub{}, Paths{})
	if _, err := factory.Build(context.Background(), validConfig()); err == nil {
		t.Fatal("expected missing managed interface to be rejected")
	}
}

func TestParticipantFactoryRejectsDuplicateManagedMAC(t *testing.T) {
	config := validConfig()
	config.Interfaces[1].PermanentMAC = config.Interfaces[0].PermanentMAC
	factory := NewParticipantFactory(runnerStub{}, discovererStub{items: []domain.ObservedInterface{
		{IfName: "enp1s0", MAC: "02:00:00:00:00:01"},
	}}, Paths{})
	if _, err := factory.Build(context.Background(), config); err == nil {
		t.Fatal("expected duplicate managed MAC to be rejected")
	}
}

func TestParticipantFactoryIgnoresManagedBridgeWithInheritedPortMAC(t *testing.T) {
	config := validConfig()
	factory := NewParticipantFactory(runnerStub{}, discovererStub{items: []domain.ObservedInterface{
		{IfName: "enp1s0", MAC: "02:00:00:00:00:01"},
		{IfName: "enp2s0", MAC: "02:00:00:00:00:02"},
		{IfName: config.LAN.BridgeName, MAC: "02:00:00:00:00:02"},
	}}, Paths{})
	if _, err := factory.Build(context.Background(), config); err != nil {
		t.Fatal(err)
	}
}

func TestParticipantFactoryResolvesDockerBridgeZoneMembers(t *testing.T) {
	factory := NewParticipantFactory(runnerStub{}, discovererStub{}, Paths{}, WithDockerInventory(dockerInventoryStub{inventory: domain.DockerInventory{
		Available: true,
		Networks: []domain.DockerNetwork{
			{Driver: "bridge", InterfaceName: "docker0"},
			{Driver: "host"},
		},
	}}))
	inventory, err := factory.dockerInventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Networks) != 2 || inventory.Networks[0].InterfaceName != "docker0" {
		t.Fatalf("Docker inventory = %#v", inventory)
	}
}

func validConfig() domain.ConfigSnapshot {
	settings := domain.DefaultNetworkSettings()
	settings.LAN.PortInterfaceIDs = []string{"lan"}
	return domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{
			{ID: "wan", PermanentMAC: "02:00:00:00:00:01", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}, MTU: 1500},
			{ID: "lan", PermanentMAC: "02:00:00:00:00:02", Purpose: domain.PurposeLANPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}, MTU: 1500},
		},
		LAN:        settings.LAN,
		DHCP:       settings.DHCP,
		Forwarding: settings.Forwarding,
	}
}
