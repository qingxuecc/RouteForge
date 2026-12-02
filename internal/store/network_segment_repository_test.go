package store

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestAdoptNetworkBridgeStoresPortsAndSegmentInOneGeneration(t *testing.T) {
	repository := testRepository(t, "routeforge-bridge-adoption-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	port := domain.ManagedInterface{
		ID: "port-one", DisplayName: "enp1s0", PermanentMAC: "02:00:00:00:00:01",
		Purpose: domain.PurposeSegmentPort, IPv4: domain.IPv4Config{Method: domain.IPv4None},
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), MTU: 1500,
	}
	segment := domain.NetworkSegment{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "192.168.50.1/24",
		DHCP:                  domain.DHCPConfig{Enabled: true, RangeStart: "192.168.50.100", RangeEnd: "192.168.50.200", Lease: "12h", Domain: "lan"},
		Attachments:           []domain.SegmentAttachment{{InterfaceID: port.ID, Mode: domain.AttachmentAccess}},
		TakeoverConnectionIDs: []string{"External LAN", "External LAN port"},
	}
	next, err := repository.AdoptNetworkBridge(ctx, 0, segment, []domain.ManagedInterface{port})
	if err != nil || next != 1 {
		t.Fatalf("generation=%d error=%v", next, err)
	}
	snapshot, err := repository.Snapshot(ctx)
	if err != nil || snapshot.Generation != 1 || len(snapshot.Interfaces) != 1 || len(snapshot.Segments) != 1 {
		t.Fatalf("snapshot=%#v error=%v", snapshot, err)
	}
	if snapshot.Segments[0].IPv4CIDR != "192.168.50.1/24" || len(snapshot.Segments[0].TakeoverConnectionIDs) != 2 {
		t.Fatalf("segment=%#v", snapshot.Segments[0])
	}
}
