package networkmanager

import (
	"testing"

	"routeforge/internal/domain"
)

func TestRenderCreatesGuestBridgeAndTaggedVLAN(t *testing.T) {
	config := domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{{ID: "trunk-1", Purpose: domain.PurposeSegmentPort}},
		Segments: []domain.NetworkSegment{
			{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"},
			{ID: "guest", Name: "Guest", Kind: domain.SegmentGuest, BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24", Attachments: []domain.SegmentAttachment{{InterfaceID: "trunk-1", Mode: domain.AttachmentTagged, VLANID: 20}}},
		},
	}
	profiles, err := Render(RenderInput{Config: config, InterfaceNames: map[string]string{"trunk-1": "enp2s0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 3 {
		t.Fatalf("profiles=%#v", profiles)
	}
	var vlan Profile
	for _, profile := range profiles {
		if profile.Type == "vlan" {
			vlan = profile
		}
	}
	if vlan.Type != "vlan" || vlan.Properties["vlan.parent"] != "enp2s0" || vlan.Properties["vlan.id"] != "20" || vlan.Properties["connection.controller"] != "br-guest" {
		t.Fatalf("VLAN profile=%#v", vlan)
	}
}
