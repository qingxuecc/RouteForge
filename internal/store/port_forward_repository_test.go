package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
)

func TestPortForwardRepositoryCRUDUpdatesGenerationAndSnapshot(t *testing.T) {
	repository := testRepository(t, "routeforge-port-forward-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	item := domain.PortForward{
		ID: "forward-1", Name: "HTTPS", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP,
		ExternalPort: 8443, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 443,
		CreatedAt: now, UpdatedAt: now,
	}
	generation, err := repository.CreatePortForward(ctx, 0, item)
	if err != nil || generation != 1 {
		t.Fatalf("create generation = %d, error = %v", generation, err)
	}
	snapshot, err := repository.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 1 || len(snapshot.PortForwards) != 1 || snapshot.PortForwards[0].TargetIP != "10.10.1.50" {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	item.Name = "Secure Web"
	item.UpdatedAt = now.Add(time.Minute)
	generation, err = repository.UpdatePortForward(ctx, 1, item)
	if err != nil || generation != 2 {
		t.Fatalf("update generation = %d, error = %v", generation, err)
	}
	generation, err = repository.DeletePortForward(ctx, 2, item.ID)
	if err != nil || generation != 3 {
		t.Fatalf("delete generation = %d, error = %v", generation, err)
	}
	snapshot, err = repository.Snapshot(ctx)
	if err != nil || len(snapshot.PortForwards) != 0 {
		t.Fatalf("final snapshot = %#v, error = %v", snapshot, err)
	}
}

func TestPortForwardRepositoryEnforcesGenerationAndUniqueWANPort(t *testing.T) {
	repository := testRepository(t, "routeforge-port-forward-constraints-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	item := domain.PortForward{ID: "forward-1", Name: "one", WANInterfaceID: "wan-1", Protocol: domain.ProtocolUDP, ExternalPort: 5353, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 53, CreatedAt: now, UpdatedAt: now}
	if _, err := repository.CreatePortForward(ctx, 1, item); !errors.Is(err, ErrGenerationConflict) {
		t.Fatalf("error = %v, want generation conflict", err)
	}
	if _, err := repository.CreatePortForward(ctx, 0, item); err != nil {
		t.Fatal(err)
	}
	item.ID = "forward-2"
	if _, err := repository.CreatePortForward(ctx, 1, item); err == nil {
		t.Fatal("expected duplicate WAN protocol/port to be rejected")
	}
}
