package networkmanager

import (
	"context"
	"testing"

	"routeforge/internal/domain"
)

func TestValidateProfileOwnershipRequiresExplicitBridgeImport(t *testing.T) {
	config := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24",
	}}}
	runner := &scriptedRunner{results: []scriptedResult{{output: "External LAN:uuid:bridge:br-lan:/etc/NetworkManager/system-connections/lan.nmconnection"}}}
	err := ValidateProfileOwnership(context.Background(), runner, config, nil, []domain.ObservedInterface{{IfName: "br-lan"}})
	if err == nil {
		t.Fatal("expected external bridge profile conflict")
	}
}

func TestValidateProfileOwnershipAllowsRecordedTakeover(t *testing.T) {
	config := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24",
		TakeoverConnectionIDs: []string{"External LAN"},
	}}}
	runner := &scriptedRunner{results: []scriptedResult{{output: "External LAN:uuid:bridge:br-lan:/etc/NetworkManager/system-connections/lan.nmconnection"}}}
	if err := ValidateProfileOwnership(context.Background(), runner, config, nil, []domain.ObservedInterface{{IfName: "br-lan"}}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateProfileOwnershipAcceptsConsumedTakeover(t *testing.T) {
	config := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24",
		TakeoverConnectionIDs: []string{"External LAN"},
	}}}
	runner := &scriptedRunner{results: []scriptedResult{{output: `routeforge\:bridge\:br-lan:uuid:bridge:br-lan:/etc/NetworkManager/system-connections/routeforge-bridge.nmconnection`}}}
	if err := ValidateProfileOwnership(context.Background(), runner, config, nil, []domain.ObservedInterface{{IfName: "br-lan"}}); err != nil {
		t.Fatal(err)
	}
}
