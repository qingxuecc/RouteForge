package service

import (
	"context"
	"testing"

	"routeforge/internal/domain"
)

type bridgeRepositoryStub struct {
	snapshot domain.ConfigSnapshot
	segment  domain.NetworkSegment
	created  []domain.ManagedInterface
}

func (r *bridgeRepositoryStub) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return r.snapshot, nil
}

func (r *bridgeRepositoryStub) AdoptNetworkBridge(_ context.Context, generation int64, segment domain.NetworkSegment, created []domain.ManagedInterface) (int64, error) {
	r.segment = segment
	r.created = created
	return generation + 1, nil
}

type bridgeInspectorStub struct{ bridges []domain.ObservedBridge }

func (i bridgeInspectorStub) Bridges(context.Context) ([]domain.ObservedBridge, error) {
	return i.bridges, nil
}

func TestBridgeServiceReverseModelsExistingBridgeAtomically(t *testing.T) {
	repository := &bridgeRepositoryStub{snapshot: domain.ConfigSnapshot{
		Generation: 4,
		Segments: []domain.NetworkSegment{{
			ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24",
			DHCP: domain.DHCPConfig{Enabled: true, RangeStart: "10.10.1.100", RangeEnd: "10.10.1.200", Lease: "12h", Domain: "lan"},
		}},
	}}
	inspector := bridgeInspectorStub{bridges: []domain.ObservedBridge{{
		IfName: "br-lan", Addresses: []string{"192.168.50.1/24"},
		Ports: []domain.ObservedBridgePort{{IfName: "enp1s0", MAC: "02:00:00:00:00:01", MTU: 1500}},
		Connections: []domain.NetworkManagerConnection{
			{ID: "LAN", UUID: "bridge", Type: "bridge", Device: "br-lan", SnapshotEligible: true},
			{ID: "LAN port", UUID: "port", Type: "ethernet", Device: "enp1s0", SnapshotEligible: true},
		},
	}}}
	service := NewBridgeService(repository, inspector)
	generation, candidates, err := service.List(context.Background())
	if err != nil || generation != 4 || len(candidates) != 1 || !candidates[0].Adoptable {
		t.Fatalf("generation=%d candidates=%#v error=%v", generation, candidates, err)
	}
	if candidates[0].SuggestedSegment.IPv4CIDR != "192.168.50.1/24" || len(candidates[0].TakeoverConnectionIDs) != 2 {
		t.Fatalf("candidate = %#v", candidates[0])
	}
	next, segment, err := service.Adopt(context.Background(), 4, "br-lan", domain.BridgeAdoptionRequest{
		SegmentID: "lan", Name: "LAN", Kind: domain.SegmentLAN, IPv4CIDR: "192.168.50.1/24",
		DHCP: domain.DHCPConfig{Enabled: true, RangeStart: "192.168.50.100", RangeEnd: "192.168.50.200", Lease: "12h", Domain: "lan"},
	})
	if err != nil || next != 5 || len(repository.created) != 1 || len(segment.Attachments) != 1 {
		t.Fatalf("next=%d segment=%#v created=%#v error=%v", next, segment, repository.created, err)
	}
	if repository.created[0].Purpose != domain.PurposeSegmentPort || repository.created[0].IPv4.Method != domain.IPv4None {
		t.Fatalf("created interface = %#v", repository.created[0])
	}
}

func TestBridgeServiceRejectsUnmanagedKernelBridge(t *testing.T) {
	snapshot := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"}}}
	candidates := buildBridgeCandidates(snapshot, []domain.ObservedBridge{{IfName: "br-lan", Addresses: []string{"10.10.1.1/24"}}})
	if len(candidates) != 1 || candidates[0].Adoptable || !hasBridgeErrors(candidates[0].Conflicts) {
		t.Fatalf("candidates = %#v", candidates)
	}
}

func TestBridgeServiceRejectsUnsupportedExistingVLANPort(t *testing.T) {
	snapshot := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"}}}
	candidates := buildBridgeCandidates(snapshot, []domain.ObservedBridge{{
		IfName: "br-lan", Addresses: []string{"10.10.1.1/24"},
		Ports: []domain.ObservedBridgePort{{IfName: "vlan10", MAC: "02:00:00:00:00:10"}},
		Connections: []domain.NetworkManagerConnection{
			{ID: "LAN", Type: "bridge", Device: "br-lan", SnapshotEligible: true},
			{ID: "LAN VLAN", Type: "vlan", Device: "vlan10", SnapshotEligible: true},
		},
	}})
	if len(candidates) != 1 || candidates[0].Adoptable {
		t.Fatalf("candidates = %#v", candidates)
	}
	found := false
	for _, conflict := range candidates[0].Conflicts {
		found = found || conflict.Code == "unsupported_vlan_port_import"
	}
	if !found {
		t.Fatalf("missing VLAN conflict: %#v", candidates[0].Conflicts)
	}
}

func TestBridgeServiceRejectsProfileOutsideSnapshotDirectory(t *testing.T) {
	snapshot := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"}}}
	candidates := buildBridgeCandidates(snapshot, []domain.ObservedBridge{{
		IfName: "br-lan", Addresses: []string{"10.10.1.1/24"},
		Connections: []domain.NetworkManagerConnection{{ID: "Runtime LAN", Type: "bridge", Device: "br-lan", SnapshotEligible: false}},
	}})
	if len(candidates) != 1 || candidates[0].Adoptable {
		t.Fatalf("candidates = %#v", candidates)
	}
	found := false
	for _, conflict := range candidates[0].Conflicts {
		found = found || conflict.Code == "unsafe_networkmanager_profile_path"
	}
	if !found {
		t.Fatalf("missing unsafe path conflict: %#v", candidates[0].Conflicts)
	}
}
