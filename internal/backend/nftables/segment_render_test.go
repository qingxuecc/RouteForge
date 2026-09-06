package nftables

import (
	"strings"
	"testing"

	"routeforge/internal/domain"
)

func TestRenderGuestAllowsOnlyWANAndRouterServices(t *testing.T) {
	rules, err := Render(RenderInput{
		WANIfName: "enp1s0",
		Segments: []domain.NetworkSegment{
			{ID: "lan", Kind: domain.SegmentLAN, BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"},
			{ID: "guest", Kind: domain.SegmentGuest, BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`iifname "br-guest" oifname "enp1s0" accept`,
		`iifname "br-guest" oifname "br-lan" drop`,
		`iifname "br-guest" udp dport { 53, 67 } accept`,
		`iifname "br-guest" drop comment "routeforge:zone-guest-input-deny"`,
		`ip saddr { 10.10.1.0/24, 10.20.0.0/24 } masquerade`,
	} {
		if !strings.Contains(rules, expected) {
			t.Fatalf("missing %q in:\n%s", expected, rules)
		}
	}
	if strings.Contains(rules, `iifname "br-guest" tcp dport { 53, 80, 443 }`) {
		t.Fatalf("Guest bridge exposes management ports:\n%s", rules)
	}
}

func TestRenderPrebuildsManagedWANGroupMapAndStickyMarks(t *testing.T) {
	uplink := domain.Uplink{ID: "fiber", Type: domain.UplinkEthernet, Enabled: true}
	rules, err := Render(RenderInput{
		WANIfName: "enp1s0", LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"},
		Uplinks: []domain.Uplink{uplink}, UplinkIfNames: map[string]string{"fiber": "enp1s0"},
		WANGroups:       []domain.WANGroup{{ID: "primary", Mode: domain.WANGroupFailover, Members: []domain.WANGroupMember{{UplinkID: "fiber", Priority: 1, Weight: 1}}}},
		RoutingPolicies: []domain.RoutingPolicy{{ID: "lan-out", Priority: 10, Protocol: domain.RoutingAny, WANGroupID: "primary", Enabled: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"table inet routeforge_policy", "map " + domain.WANGroupMapName("primary"), "numgen random mod 100 map @" + domain.WANGroupMapName("primary"), "ct mark set meta mark return"} {
		if !strings.Contains(rules, expected) {
			t.Fatalf("missing %q in:\n%s", expected, rules)
		}
	}
}
