package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/store"
)

type NetworkSegmentRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	CreateNetworkSegment(context.Context, int64, domain.NetworkSegment) (int64, error)
	UpdateNetworkSegment(context.Context, int64, domain.NetworkSegment) (int64, error)
	DeleteNetworkSegment(context.Context, int64, string) (int64, error)
}

type NetworkSegmentService struct {
	repository  NetworkSegmentRepository
	bridgeGuard BridgeSegmentGuard
	audit       AuditRecorder
}

type BridgeSegmentGuard interface {
	ValidateSegment(context.Context, domain.ConfigSnapshot, domain.NetworkSegment) error
}

func NewNetworkSegmentService(repository NetworkSegmentRepository, audit ...AuditRecorder) *NetworkSegmentService {
	service := &NetworkSegmentService{repository: repository}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func NewNetworkSegmentServiceWithBridgeGuard(repository NetworkSegmentRepository, guard BridgeSegmentGuard, audit ...AuditRecorder) *NetworkSegmentService {
	service := NewNetworkSegmentService(repository, audit...)
	service.bridgeGuard = guard
	return service
}

func (s *NetworkSegmentService) List(ctx context.Context) (int64, []domain.NetworkSegment, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.Segments, err
}

func (s *NetworkSegmentService) Create(ctx context.Context, generation int64, segment domain.NetworkSegment) (next int64, result domain.NetworkSegment, resultErr error) {
	segment.ID = strings.TrimSpace(segment.ID)
	// Takeover authorization can only be minted by BridgeService after fresh
	// discovery; never trust it on the regular segment endpoint.
	segment.TakeoverConnectionIDs = nil
	defer func() {
		recordConfigAudit(s.audit, ctx, "network_segment.create", "network_segment", segment.ID, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	for _, existing := range snapshot.Segments {
		if existing.ID == segment.ID {
			return 0, result, errors.New("network segment ID already exists")
		}
	}
	segment.Name = strings.TrimSpace(segment.Name)
	snapshot.Segments = append(snapshot.Segments, segment)
	if err := validateSegmentDraft(snapshot); err != nil {
		return 0, result, err
	}
	if s.bridgeGuard != nil {
		if err := s.bridgeGuard.ValidateSegment(ctx, snapshot, segment); err != nil {
			return 0, result, err
		}
	}
	next, resultErr = s.repository.CreateNetworkSegment(ctx, generation, segment)
	return next, segment, resultErr
}

func (s *NetworkSegmentService) Update(ctx context.Context, generation int64, id string, segment domain.NetworkSegment) (next int64, result domain.NetworkSegment, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "network_segment.update", "network_segment", id, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	found := false
	for index := range snapshot.Segments {
		if snapshot.Segments[index].ID == id {
			existing := snapshot.Segments[index]
			segment.ID = id
			segment.Name = strings.TrimSpace(segment.Name)
			if segment.BridgeName == existing.BridgeName {
				segment.TakeoverConnectionIDs = append([]string(nil), existing.TakeoverConnectionIDs...)
			} else {
				segment.TakeoverConnectionIDs = nil
			}
			snapshot.Segments[index] = segment
			found = true
			break
		}
	}
	if !found {
		return 0, result, store.ErrNotFound
	}
	if id == "lan" && segment.Kind != domain.SegmentLAN {
		return 0, result, store.ErrDefaultSegment
	}
	if err := validateSegmentDraft(snapshot); err != nil {
		return 0, result, err
	}
	if s.bridgeGuard != nil {
		if err := s.bridgeGuard.ValidateSegment(ctx, snapshot, segment); err != nil {
			return 0, result, err
		}
	}
	next, resultErr = s.repository.UpdateNetworkSegment(ctx, generation, segment)
	return next, segment, resultErr
}

func (s *NetworkSegmentService) Delete(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "network_segment.delete", "network_segment", id, generation, next, resultErr)
	}()
	return s.repository.DeleteNetworkSegment(ctx, generation, id)
}

func validateSegmentDraft(snapshot domain.ConfigSnapshot) error {
	result := planner.ValidateAndPlan(snapshot)
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == planner.SeverityError && strings.HasPrefix(diagnostic.Path, "segments") {
			return fmt.Errorf("%s: %s", diagnostic.Code, diagnostic.Message)
		}
	}
	return nil
}
