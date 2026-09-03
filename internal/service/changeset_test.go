package service

import (
	"context"
	"errors"
	"testing"

	"routeforge/internal/domain"
)

type fakeChangeSetRepository struct {
	snapshot domain.ConfigSnapshot
	created  domain.ChangeSet
}

func (r *fakeChangeSetRepository) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return r.snapshot, nil
}
func (r *fakeChangeSetRepository) CreateChangeSet(_ context.Context, item domain.ChangeSet) error {
	r.created = item
	return nil
}
func (r *fakeChangeSetRepository) ChangeSet(context.Context, string) (domain.ChangeSet, error) {
	return r.created, nil
}
func (r *fakeChangeSetRepository) LatestActiveChangeSet(context.Context) (*domain.ChangeSet, error) {
	return nil, nil
}

func TestCreateChangeSetFreezesValidConfiguration(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	repository := &fakeChangeSetRepository{snapshot: domain.ConfigSnapshot{
		Generation: 7,
		Interfaces: []domain.ManagedInterface{
			{ID: "wan", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}},
			{ID: "lan", Purpose: domain.PurposeLANPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}},
		},
		LAN: domain.LANConfig{BridgeName: settings.LAN.BridgeName, CIDR: settings.LAN.CIDR, PortInterfaceIDs: []string{"lan"}}, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
	}}
	item, err := NewChangeSetService(repository).Create(context.Background(), 7, true)
	if err != nil {
		t.Fatal(err)
	}
	if item.State != domain.ChangeSetValidated {
		t.Fatalf("state = %q", item.State)
	}
	if len(item.Config) == 0 || len(item.Plan) == 0 {
		t.Fatal("expected config and plan to be frozen")
	}
	if !item.WarningsAcknowledged {
		t.Fatal("expected warning acknowledgement to be persisted")
	}
	if repository.created.ID != item.ID {
		t.Fatal("expected created changeset")
	}
}

func TestCreateChangeSetRequiresWarningAcknowledgement(t *testing.T) {
	settings := domain.DefaultNetworkSettings()
	repository := &fakeChangeSetRepository{snapshot: domain.ConfigSnapshot{
		Generation: 3,
		Interfaces: []domain.ManagedInterface{
			{ID: "wan", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}},
		},
		LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
	}}
	_, err := NewChangeSetService(repository).Create(context.Background(), 3, false)
	if !errors.Is(err, ErrWarningsNotAcknowledged) {
		t.Fatalf("error = %v, want ErrWarningsNotAcknowledged", err)
	}
}
