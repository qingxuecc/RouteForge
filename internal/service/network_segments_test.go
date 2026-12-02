package service

import (
	"context"
	"testing"

	"routeforge/internal/domain"
)

type networkSegmentRepositoryStub struct {
	snapshot domain.ConfigSnapshot
	saved    domain.NetworkSegment
}

func (r *networkSegmentRepositoryStub) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return r.snapshot, nil
}
func (r *networkSegmentRepositoryStub) CreateNetworkSegment(_ context.Context, generation int64, segment domain.NetworkSegment) (int64, error) {
	r.saved = segment
	return generation + 1, nil
}
func (r *networkSegmentRepositoryStub) UpdateNetworkSegment(_ context.Context, generation int64, segment domain.NetworkSegment) (int64, error) {
	r.saved = segment
	return generation + 1, nil
}
func (r *networkSegmentRepositoryStub) DeleteNetworkSegment(context.Context, int64, string) (int64, error) {
	return 0, nil
}

func TestRegularSegmentEndpointsCannotMintTakeoverAuthorization(t *testing.T) {
	lan := domain.NetworkSegment{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24", DHCP: domain.DHCPConfig{Enabled: false}}
	repository := &networkSegmentRepositoryStub{snapshot: domain.ConfigSnapshot{Generation: 2, Segments: []domain.NetworkSegment{lan}}}
	service := NewNetworkSegmentService(repository)
	guest := domain.NetworkSegment{
		ID: "guest", Name: "Guest", Kind: domain.SegmentGuest, BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24",
		DHCP: domain.DHCPConfig{Enabled: false}, TakeoverConnectionIDs: []string{"untrusted-profile"},
	}
	if _, _, err := service.Create(context.Background(), 2, guest); err != nil {
		t.Fatal(err)
	}
	if len(repository.saved.TakeoverConnectionIDs) != 0 {
		t.Fatalf("untrusted takeover IDs were stored: %#v", repository.saved.TakeoverConnectionIDs)
	}
}

func TestSegmentUpdatePreservesServerIssuedTakeoverAuthorization(t *testing.T) {
	lan := domain.NetworkSegment{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24",
		DHCP: domain.DHCPConfig{Enabled: false}, TakeoverConnectionIDs: []string{"External LAN"},
	}
	repository := &networkSegmentRepositoryStub{snapshot: domain.ConfigSnapshot{Generation: 2, Segments: []domain.NetworkSegment{lan}}}
	service := NewNetworkSegmentService(repository)
	updated := lan
	updated.Name = "Office LAN"
	updated.TakeoverConnectionIDs = []string{"attacker-selected-profile"}
	if _, _, err := service.Update(context.Background(), 2, "lan", updated); err != nil {
		t.Fatal(err)
	}
	if len(repository.saved.TakeoverConnectionIDs) != 1 || repository.saved.TakeoverConnectionIDs[0] != "External LAN" {
		t.Fatalf("stored takeover IDs = %#v", repository.saved.TakeoverConnectionIDs)
	}
}
