package service

import (
	"context"
	"fmt"
	"net/netip"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type IPv6Repository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	UpdateIPv6Config(context.Context, int64, domain.IPv6Config) (int64, error)
}

type IPv6Service struct {
	repository IPv6Repository
	audit      AuditRecorder
}

func NewIPv6Service(repository IPv6Repository, audit ...AuditRecorder) *IPv6Service {
	service := &IPv6Service{repository: repository}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *IPv6Service) Get(ctx context.Context) (int64, domain.IPv6Config, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.IPv6, err
}

func (s *IPv6Service) Save(ctx context.Context, generation int64, config domain.IPv6Config) (next int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "ipv6.save", "ipv6_config", "global", generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snapshot.Generation != generation {
		return 0, store.ErrGenerationConflict
	}
	if err := validateIPv6Config(config, snapshot.Segments); err != nil {
		return 0, err
	}
	return s.repository.UpdateIPv6Config(ctx, generation, config)
}

func validateIPv6Config(config domain.IPv6Config, segments []domain.NetworkSegment) error {
	if config.WAN.Mode != domain.IPv6WANDisabled && config.WAN.Mode != domain.IPv6WANDHCPv6PD && config.WAN.Mode != domain.IPv6WANStatic {
		return fmt.Errorf("invalid IPv6 WAN mode")
	}
	if config.WAN.Mode == domain.IPv6WANDHCPv6PD && config.WAN.PrefixHint != "" {
		prefix, err := netip.ParsePrefix(config.WAN.PrefixHint)
		if err != nil || !prefix.Addr().Is6() || prefix.Bits() > 64 {
			return fmt.Errorf("IPv6 PD prefix hint must be an IPv6 prefix no longer than /64")
		}
	}
	if config.WAN.Mode == domain.IPv6WANStatic {
		prefix, err := netip.ParsePrefix(config.WAN.StaticPrefix)
		if err != nil || !prefix.Addr().Is6() {
			return fmt.Errorf("static IPv6 WAN prefix is invalid")
		}
	}
	known := map[string]bool{}
	for _, segment := range segments {
		known[segment.ID] = true
	}
	usedSubnet := map[uint16]bool{}
	for _, segment := range config.Segments {
		if !known[segment.SegmentID] {
			return fmt.Errorf("IPv6 references unknown segment %s", segment.SegmentID)
		}
		if segment.AddressMode != domain.IPv6SLAAC && segment.AddressMode != domain.IPv6Stateless && segment.AddressMode != domain.IPv6Stateful {
			return fmt.Errorf("invalid IPv6 address mode for segment %s", segment.SegmentID)
		}
		switch segment.Mode {
		case domain.IPv6SegmentDisabled:
		case domain.IPv6SegmentDelegated:
			if config.WAN.Mode != domain.IPv6WANDHCPv6PD {
				return fmt.Errorf("delegated segment IPv6 requires DHCPv6-PD WAN mode")
			}
			if usedSubnet[segment.SubnetID] {
				return fmt.Errorf("IPv6 delegated subnet IDs must be unique")
			}
			usedSubnet[segment.SubnetID] = true
		case domain.IPv6SegmentStatic:
			prefix, err := netip.ParsePrefix(segment.StaticPrefix)
			if err != nil || !prefix.Addr().Is6() || prefix.Bits() != 64 {
				return fmt.Errorf("segment %s static IPv6 prefix must be /64", segment.SegmentID)
			}
		default:
			return fmt.Errorf("invalid IPv6 mode for segment %s", segment.SegmentID)
		}
		for _, value := range segment.RDNSS {
			address, err := netip.ParseAddr(value)
			if err != nil || !address.Is6() {
				return fmt.Errorf("segment %s RDNSS must contain IPv6 addresses", segment.SegmentID)
			}
		}
	}
	return nil
}
