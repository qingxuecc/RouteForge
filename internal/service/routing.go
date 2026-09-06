package service

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type RoutingRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	PutWANGroup(context.Context, int64, domain.WANGroup, bool) (int64, error)
	DeleteWANGroup(context.Context, int64, string) (int64, error)
	PutRoutingPolicy(context.Context, int64, domain.RoutingPolicy, bool) (int64, error)
	DeleteRoutingPolicy(context.Context, int64, string) (int64, error)
}

type RoutingService struct {
	repository RoutingRepository
	audit      AuditRecorder
}

func NewRoutingService(repository RoutingRepository, audit ...AuditRecorder) *RoutingService {
	service := &RoutingService{repository: repository}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *RoutingService) ListGroups(ctx context.Context) (int64, []domain.WANGroup, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.WANGroups, err
}

func (s *RoutingService) CreateGroup(ctx context.Context, generation int64, item domain.WANGroup) (next int64, result domain.WANGroup, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wan_group.create", "wan_group", item.ID, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	result = normalizeGroup(item)
	if groupByID(snapshot.WANGroups, result.ID) != nil {
		return 0, result, fmt.Errorf("WAN group ID already exists")
	}
	if err := validateGroup(result, snapshot.Uplinks); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutWANGroup(ctx, generation, result, true)
	return next, result, resultErr
}

func (s *RoutingService) UpdateGroup(ctx context.Context, generation int64, id string, item domain.WANGroup) (next int64, result domain.WANGroup, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wan_group.update", "wan_group", id, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	if groupByID(snapshot.WANGroups, id) == nil {
		return 0, result, store.ErrNotFound
	}
	item.ID = id
	result = normalizeGroup(item)
	if err := validateGroup(result, snapshot.Uplinks); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutWANGroup(ctx, generation, result, false)
	return next, result, resultErr
}

func (s *RoutingService) DeleteGroup(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wan_group.delete", "wan_group", id, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snapshot.Generation != generation {
		return 0, store.ErrGenerationConflict
	}
	for _, policy := range snapshot.RoutingPolicies {
		if policy.WANGroupID == id {
			return 0, fmt.Errorf("WAN group is referenced by routing policy %s", policy.ID)
		}
	}
	return s.repository.DeleteWANGroup(ctx, generation, id)
}

func (s *RoutingService) ListPolicies(ctx context.Context) (int64, []domain.RoutingPolicy, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.RoutingPolicies, err
}

func (s *RoutingService) CreatePolicy(ctx context.Context, generation int64, item domain.RoutingPolicy) (next int64, result domain.RoutingPolicy, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "routing_policy.create", "routing_policy", item.ID, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	result = normalizePolicy(item)
	if policyByID(snapshot.RoutingPolicies, result.ID) != nil {
		return 0, result, fmt.Errorf("routing policy ID already exists")
	}
	if err := validatePolicy(result, snapshot); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutRoutingPolicy(ctx, generation, result, true)
	return next, result, resultErr
}

func (s *RoutingService) UpdatePolicy(ctx context.Context, generation int64, id string, item domain.RoutingPolicy) (next int64, result domain.RoutingPolicy, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "routing_policy.update", "routing_policy", id, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	if policyByID(snapshot.RoutingPolicies, id) == nil {
		return 0, result, store.ErrNotFound
	}
	item.ID = id
	result = normalizePolicy(item)
	if err := validatePolicy(result, snapshot); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutRoutingPolicy(ctx, generation, result, false)
	return next, result, resultErr
}

func (s *RoutingService) DeletePolicy(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "routing_policy.delete", "routing_policy", id, generation, next, resultErr)
	}()
	return s.repository.DeleteRoutingPolicy(ctx, generation, id)
}

func normalizeGroup(item domain.WANGroup) domain.WANGroup {
	item.ID, item.Name = strings.TrimSpace(item.ID), strings.TrimSpace(item.Name)
	item.Members = append([]domain.WANGroupMember(nil), item.Members...)
	sort.Slice(item.Members, func(i, j int) bool { return item.Members[i].UplinkID < item.Members[j].UplinkID })
	return item
}

func validateGroup(item domain.WANGroup, uplinks []domain.Uplink) error {
	if !uplinkIDPattern.MatchString(item.ID) || item.Name == "" || !item.Mode.Valid() || len(item.Members) == 0 {
		return fmt.Errorf("WAN group identity, mode, and members are required")
	}
	known, seen, priorities := map[string]bool{}, map[string]bool{}, map[int]bool{}
	for _, uplink := range uplinks {
		if uplink.Enabled {
			known[uplink.ID] = true
		}
	}
	for _, member := range item.Members {
		if !known[member.UplinkID] || seen[member.UplinkID] {
			return fmt.Errorf("WAN group contains an unknown or duplicate uplink")
		}
		if member.Priority < 1 || member.Priority > 255 || member.Weight < 1 || member.Weight > 100 {
			return fmt.Errorf("WAN group priority must be 1-255 and weight 1-100")
		}
		if item.Mode == domain.WANGroupFailover && priorities[member.Priority] {
			return fmt.Errorf("failover priorities must be unique")
		}
		seen[member.UplinkID], priorities[member.Priority] = true, true
	}
	return nil
}

func normalizePolicy(item domain.RoutingPolicy) domain.RoutingPolicy {
	item.ID, item.Name = strings.TrimSpace(item.ID), strings.TrimSpace(item.Name)
	item.SourceCIDR, item.DestinationCIDR = strings.TrimSpace(item.SourceCIDR), strings.TrimSpace(item.DestinationCIDR)
	item.UplinkID, item.WANGroupID = strings.TrimSpace(item.UplinkID), strings.TrimSpace(item.WANGroupID)
	return item
}

func validatePolicy(item domain.RoutingPolicy, snapshot domain.ConfigSnapshot) error {
	if !uplinkIDPattern.MatchString(item.ID) || item.Name == "" || item.Priority < 1 || item.Priority > 32765 || !item.Protocol.Valid() {
		return fmt.Errorf("routing policy identity, priority, or protocol is invalid")
	}
	for _, existing := range snapshot.RoutingPolicies {
		if existing.ID != item.ID && existing.Priority == item.Priority {
			return fmt.Errorf("routing policy priority must be unique")
		}
	}
	for _, value := range []string{item.SourceCIDR, item.DestinationCIDR} {
		if value != "" {
			if _, err := netip.ParsePrefix(value); err != nil {
				return fmt.Errorf("routing policy CIDRs must be valid prefixes")
			}
		}
	}
	if (item.SourcePort != nil || item.DestinationPort != nil) && item.Protocol != domain.RoutingTCP && item.Protocol != domain.RoutingUDP {
		return fmt.Errorf("port matching requires TCP or UDP")
	}
	for _, ports := range []*domain.PortRange{item.SourcePort, item.DestinationPort} {
		if ports != nil && (ports.Start == 0 || ports.End < ports.Start) {
			return fmt.Errorf("routing policy port range is invalid")
		}
	}
	if (item.UplinkID == "") == (item.WANGroupID == "") {
		return fmt.Errorf("routing policy must select exactly one uplink or WAN group")
	}
	if item.UplinkID != "" {
		if uplinkByID(snapshot.Uplinks, item.UplinkID) == nil {
			return fmt.Errorf("routing policy references an unknown uplink")
		}
	}
	if item.WANGroupID != "" {
		if groupByID(snapshot.WANGroups, item.WANGroupID) == nil {
			return fmt.Errorf("routing policy references an unknown WAN group")
		}
	}
	return nil
}

func uplinkByID(items []domain.Uplink, id string) *domain.Uplink {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}
func groupByID(items []domain.WANGroup, id string) *domain.WANGroup {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}
func policyByID(items []domain.RoutingPolicy, id string) *domain.RoutingPolicy {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}
