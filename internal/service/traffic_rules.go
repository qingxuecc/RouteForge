package service

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type TrafficRuleRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	CreateTrafficRule(context.Context, int64, domain.TrafficRule) (int64, error)
	UpdateTrafficRule(context.Context, int64, domain.TrafficRule) (int64, error)
	DeleteTrafficRule(context.Context, int64, string) (int64, error)
}

type TrafficRuleService struct {
	repository TrafficRuleRepository
	audit      AuditRecorder
	now        func() time.Time
}

func NewTrafficRuleService(repository TrafficRuleRepository, audit ...AuditRecorder) *TrafficRuleService {
	service := &TrafficRuleService{repository: repository, now: time.Now}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *TrafficRuleService) List(ctx context.Context) (int64, []domain.TrafficRule, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.TrafficRules, err
}

func (s *TrafficRuleService) Create(ctx context.Context, generation int64, request domain.TrafficRuleRequest) (nextGeneration int64, item domain.TrafficRule, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "traffic_rule.create", "traffic_rule", item.ID, generation, nextGeneration, resultErr)
	}()
	if err := s.requireGenerationAndValidate(ctx, generation, request); err != nil {
		return 0, item, err
	}
	now := s.now().UTC()
	item = trafficRuleFromRequest(uuid.NewString(), request, now, now)
	nextGeneration, resultErr = s.repository.CreateTrafficRule(ctx, generation, item)
	return nextGeneration, item, resultErr
}

func (s *TrafficRuleService) Update(ctx context.Context, generation int64, id string, request domain.TrafficRuleRequest) (nextGeneration int64, item domain.TrafficRule, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "traffic_rule.update", "traffic_rule", id, generation, nextGeneration, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, item, err
	}
	if snapshot.Generation != generation {
		return 0, item, store.ErrGenerationConflict
	}
	if err := validateTrafficRuleRequest(request); err != nil {
		return 0, item, err
	}
	existing, ok := findTrafficRule(snapshot.TrafficRules, id)
	if !ok {
		return 0, item, store.ErrNotFound
	}
	item = trafficRuleFromRequest(id, request, existing.CreatedAt, s.now().UTC())
	nextGeneration, resultErr = s.repository.UpdateTrafficRule(ctx, generation, item)
	return nextGeneration, item, resultErr
}

func (s *TrafficRuleService) Delete(ctx context.Context, generation int64, id string) (nextGeneration int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "traffic_rule.delete", "traffic_rule", id, generation, nextGeneration, resultErr)
	}()
	return s.repository.DeleteTrafficRule(ctx, generation, id)
}

func (s *TrafficRuleService) requireGenerationAndValidate(ctx context.Context, generation int64, request domain.TrafficRuleRequest) error {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return err
	}
	if snapshot.Generation != generation {
		return store.ErrGenerationConflict
	}
	return validateTrafficRuleRequest(request)
}

func validateTrafficRuleRequest(request domain.TrafficRuleRequest) error {
	name := strings.TrimSpace(request.Name)
	if name == "" || len(name) > 80 {
		return fmt.Errorf("traffic rule name must contain 1-80 characters")
	}
	if request.Priority < 1 || request.Priority > 9999 {
		return fmt.Errorf("traffic rule priority must be between 1 and 9999")
	}
	if !request.Family.Valid() || !request.Protocol.Valid() || !request.Action.Valid() {
		return fmt.Errorf("traffic rule family, protocol, or action is invalid")
	}
	if !trafficSourceZone(request.SourceZone) || !trafficDestinationZone(request.DestinationZone) {
		return fmt.Errorf("traffic rule source or destination Zone is invalid")
	}
	if (request.Protocol == domain.TrafficProtocolAny || request.Protocol == domain.TrafficProtocolICMP) && (request.SourcePort != 0 || request.DestinationPort != 0) {
		return fmt.Errorf("ports are supported only for TCP and UDP traffic rules")
	}
	sourceFamily, err := validateTrafficCIDR(request.SourceCIDR, request.Family)
	if err != nil {
		return fmt.Errorf("source CIDR: %w", err)
	}
	destinationFamily, err := validateTrafficCIDR(request.DestinationCIDR, request.Family)
	if err != nil {
		return fmt.Errorf("destination CIDR: %w", err)
	}
	if request.Family == domain.TrafficFamilyAny && sourceFamily != "" && destinationFamily != "" && sourceFamily != destinationFamily {
		return fmt.Errorf("source and destination CIDRs must use the same address family")
	}
	return nil
}

func validateTrafficCIDR(value string, family domain.TrafficRuleFamily) (domain.TrafficRuleFamily, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
	if err != nil {
		return "", fmt.Errorf("must be a valid IP prefix")
	}
	actual := domain.TrafficFamilyIPv6
	if prefix.Addr().Is4() {
		actual = domain.TrafficFamilyIPv4
	}
	if family != domain.TrafficFamilyAny && family != actual {
		return "", fmt.Errorf("does not match the selected address family")
	}
	return actual, nil
}

func trafficSourceZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneLAN || zone == domain.ZoneGuest || zone == domain.ZoneDocker || zone == domain.ZoneWAN || zone == domain.ZoneVPN
}

func trafficDestinationZone(zone domain.ZoneID) bool {
	return zone == domain.ZoneDevice || trafficSourceZone(zone)
}

func trafficRuleFromRequest(id string, request domain.TrafficRuleRequest, createdAt, updatedAt time.Time) domain.TrafficRule {
	return domain.TrafficRule{
		ID: id, Name: strings.TrimSpace(request.Name), Enabled: request.Enabled, Priority: request.Priority,
		Family: request.Family, Protocol: request.Protocol, SourceZone: request.SourceZone,
		SourceCIDR: strings.TrimSpace(request.SourceCIDR), SourcePort: request.SourcePort,
		DestinationZone: request.DestinationZone, DestinationCIDR: strings.TrimSpace(request.DestinationCIDR), DestinationPort: request.DestinationPort,
		Action: request.Action, CreatedAt: createdAt, UpdatedAt: updatedAt,
	}
}

func findTrafficRule(items []domain.TrafficRule, id string) (domain.TrafficRule, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return domain.TrafficRule{}, false
}
