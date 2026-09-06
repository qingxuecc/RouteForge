package store

import (
	"context"
	"errors"
	"testing"

	"routeforge/internal/domain"
)

func TestNetworkSegmentMigrationAndCRUD(t *testing.T) {
	repository := testRepository(t, "routeforge-segment-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	snapshot, err := repository.Snapshot(ctx)
	if err != nil || len(snapshot.Segments) != 1 || snapshot.Segments[0].ID != "lan" {
		t.Fatalf("migrated snapshot = %#v, error = %v", snapshot, err)
	}
	guest := domain.NetworkSegment{ID: "guest", Name: "Guest", Kind: domain.SegmentGuest, BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24"}
	generation, err := repository.CreateNetworkSegment(ctx, 0, guest)
	if err != nil || generation != 1 {
		t.Fatalf("create generation=%d error=%v", generation, err)
	}
	guest.Name = "Visitors"
	if generation, err = repository.UpdateNetworkSegment(ctx, 1, guest); err != nil || generation != 2 {
		t.Fatalf("update generation=%d error=%v", generation, err)
	}
	if _, err := repository.DeleteNetworkSegment(ctx, 2, "lan"); !errors.Is(err, ErrDefaultSegment) {
		t.Fatalf("delete default LAN error=%v", err)
	}
	if generation, err = repository.DeleteNetworkSegment(ctx, 2, "guest"); err != nil || generation != 3 {
		t.Fatalf("delete generation=%d error=%v", generation, err)
	}
}
