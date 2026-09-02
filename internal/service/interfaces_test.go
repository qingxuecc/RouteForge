package service

import (
	"context"
	"errors"
	"testing"

	"routeforge/internal/domain"
)

type fakeRepository struct {
	snapshot domain.ConfigSnapshot
	created  domain.ManagedInterface
}

func (r *fakeRepository) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return r.snapshot, nil
}
func (r *fakeRepository) Create(_ context.Context, expected int64, item domain.ManagedInterface) (int64, error) {
	if expected != r.snapshot.Generation {
		return 0, errors.New("unexpected generation")
	}
	r.created = item
	return expected + 1, nil
}
func (r *fakeRepository) Delete(context.Context, int64, string) (int64, error) { return 0, nil }

type fakeDiscoverer struct{ interfaces []domain.ObservedInterface }

func (d fakeDiscoverer) Interfaces(context.Context) ([]domain.ObservedInterface, error) {
	return d.interfaces, nil
}

func TestManageBindsInterfaceToObservedMAC(t *testing.T) {
	repository := &fakeRepository{snapshot: domain.ConfigSnapshot{Generation: 4}}
	service := NewInterfaceService(repository, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:wan0", IfName: "wan0", MAC: "02:00:00:00:00:01", MTU: 1500}}})
	generation, item, err := service.Manage(context.Background(), 4, "ifname:wan0", domain.InterfaceConfigRequest{DisplayName: "Uplink", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}, DefaultRoute: true, MTU: 1500})
	if err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if generation != 5 {
		t.Fatalf("generation = %d, want 5", generation)
	}
	if item.PermanentMAC != "02:00:00:00:00:01" {
		t.Fatalf("PermanentMAC = %q", item.PermanentMAC)
	}
	if repository.created.ID == "" {
		t.Fatal("expected RouteForge UUID")
	}
}

func TestManageRejectsLoopback(t *testing.T) {
	service := NewInterfaceService(&fakeRepository{}, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:lo", IfName: "lo", IsLoopback: true}}})
	_, _, err := service.Manage(context.Background(), 0, "ifname:lo", domain.InterfaceConfigRequest{DisplayName: "loopback", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}})
	if err == nil {
		t.Fatal("expected loopback to be rejected")
	}
}

func TestManageRejectsWANWithoutIPv4(t *testing.T) {
	service := NewInterfaceService(&fakeRepository{}, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:wan0", IfName: "wan0", MAC: "02:00:00:00:00:01"}}})
	_, _, err := service.Manage(context.Background(), 0, "ifname:wan0", domain.InterfaceConfigRequest{DisplayName: "Uplink", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4None}})
	if err == nil {
		t.Fatal("expected WAN without IPv4 to be rejected")
	}
}
