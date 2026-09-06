package daemon

import (
	"net/netip"
	"testing"

	"routeforge/internal/domain"
)

func TestDelegated64UsesStableSubnetID(t *testing.T) {
	prefix, err := delegated64(netip.MustParsePrefix("2001:db8:1200::/56"), 42)
	if err != nil {
		t.Fatal(err)
	}
	if got := prefix.String(); got != "2001:db8:1200:2a::/64" {
		t.Fatalf("prefix=%s", got)
	}
	if _, err := delegated64(netip.MustParsePrefix("2001:db8:1200::/60"), 16); err == nil {
		t.Fatal("oversized subnet ID accepted")
	}
}

func TestDesiredSegmentPrefixesAssignRouterAddress(t *testing.T) {
	config := domain.ConfigSnapshot{IPv6: domain.IPv6Config{Segments: []domain.IPv6SegmentConfig{{SegmentID: "lan", Mode: domain.IPv6SegmentDelegated, SubnetID: 3}}}}
	desired, err := desiredSegmentPrefixes(config, netip.MustParsePrefix("2001:db8:1200::/56"))
	if err != nil || desired["lan"] != "2001:db8:1200:3::1/64" {
		t.Fatalf("desired=%#v err=%v", desired, err)
	}
}
