package service

import (
	"testing"

	"routeforge/internal/domain"
)

func TestValidateIPv6ConfigRequiresUniqueDelegatedSubnetsAndKnownSegments(t *testing.T) {
	segments := []domain.NetworkSegment{{ID: "lan"}, {ID: "guest"}}
	config := domain.IPv6Config{WAN: domain.IPv6WANConfig{Mode: domain.IPv6WANDHCPv6PD, PrefixHint: "2001:db8::/56"}, Segments: []domain.IPv6SegmentConfig{
		{SegmentID: "lan", Mode: domain.IPv6SegmentDelegated, SubnetID: 1, AddressMode: domain.IPv6SLAAC},
		{SegmentID: "guest", Mode: domain.IPv6SegmentDelegated, SubnetID: 1, AddressMode: domain.IPv6Stateless},
	}}
	if err := validateIPv6Config(config, segments); err == nil {
		t.Fatal("duplicate delegated subnet ID accepted")
	}
	config.Segments[1].SubnetID = 2
	if err := validateIPv6Config(config, segments); err != nil {
		t.Fatalf("valid IPv6 config rejected: %v", err)
	}
	config.Segments[1].SegmentID = "missing"
	if err := validateIPv6Config(config, segments); err == nil {
		t.Fatal("unknown segment accepted")
	}
}
