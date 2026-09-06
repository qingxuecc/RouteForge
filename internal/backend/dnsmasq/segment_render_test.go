package dnsmasq

import (
	"strings"
	"testing"

	"routeforge/internal/domain"
)

func TestRenderSegmentsCreatesIndependentScopes(t *testing.T) {
	config, err := RenderSegments([]domain.NetworkSegment{
		{ID: "lan", BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24", DHCP: domain.DHCPConfig{Enabled: true, RangeStart: "10.10.1.100", RangeEnd: "10.10.1.200", Lease: "12h", Domain: "lan"}},
		{ID: "guest", BridgeName: "br-guest", IPv4CIDR: "10.20.0.1/24", DHCP: domain.DHCPConfig{Enabled: true, RangeStart: "10.20.0.100", RangeEnd: "10.20.0.200", Lease: "4h", Domain: "guest"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"interface=br-lan", "interface=br-guest", "dhcp-range=tag:br-lan,10.10.1.100", "dhcp-range=tag:br-guest,10.20.0.100"} {
		if !strings.Contains(config, expected) {
			t.Fatalf("missing %q in:\n%s", expected, config)
		}
	}
}

func TestRenderSegmentsAddsManagedIPv6RA(t *testing.T) {
	config, err := RenderSegmentsWithIPv6([]domain.NetworkSegment{{ID: "lan", BridgeName: "br-lan", IPv4CIDR: "10.10.1.1/24"}}, domain.IPv6Config{
		WAN: domain.IPv6WANConfig{Mode: domain.IPv6WANDHCPv6PD}, Segments: []domain.IPv6SegmentConfig{{SegmentID: "lan", Mode: domain.IPv6SegmentDelegated, AddressMode: domain.IPv6Stateless, RDNSS: []string{"2001:4860:4860::8888"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"enable-ra", "constructor:br-lan,ra-stateless,64", "option6:dns-server,[2001:4860:4860::8888]"} {
		if !strings.Contains(config, expected) {
			t.Fatalf("missing %q in:\n%s", expected, config)
		}
	}
}
