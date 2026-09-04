package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type PortForwardRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	CreatePortForward(context.Context, int64, domain.PortForward) (int64, error)
	UpdatePortForward(context.Context, int64, domain.PortForward) (int64, error)
	DeletePortForward(context.Context, int64, string) (int64, error)
}

type PortForwardService struct {
	repository PortForwardRepository
	docker     DockerInventoryReader
	audit      AuditRecorder
	now        func() time.Time
}

func NewPortForwardService(repository PortForwardRepository, docker DockerInventoryReader, audit ...AuditRecorder) *PortForwardService {
	service := &PortForwardService{repository: repository, docker: docker, now: time.Now}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *PortForwardService) List(ctx context.Context) (int64, []domain.PortForward, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, nil, err
	}
	return snapshot.Generation, snapshot.PortForwards, nil
}

func (s *PortForwardService) Create(ctx context.Context, generation int64, request domain.PortForwardRequest) (nextGeneration int64, item domain.PortForward, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "port_forward.create", "port_forward", item.ID, generation, nextGeneration, resultErr)
	}()
	snapshot, inventory, err := s.validationState(ctx, request.TargetZone)
	if err != nil {
		return 0, item, err
	}
	if snapshot.Generation != generation {
		return 0, item, store.ErrGenerationConflict
	}
	if err := validatePortForwardRequest(request, snapshot, inventory, ""); err != nil {
		return 0, item, err
	}
	now := s.now().UTC()
	item = portForwardFromRequest(uuid.NewString(), request, now, now)
	nextGeneration, resultErr = s.repository.CreatePortForward(ctx, generation, item)
	return nextGeneration, item, resultErr
}

func (s *PortForwardService) Update(ctx context.Context, generation int64, id string, request domain.PortForwardRequest) (nextGeneration int64, item domain.PortForward, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "port_forward.update", "port_forward", id, generation, nextGeneration, resultErr)
	}()
	snapshot, inventory, err := s.validationState(ctx, request.TargetZone)
	if err != nil {
		return 0, item, err
	}
	if snapshot.Generation != generation {
		return 0, item, store.ErrGenerationConflict
	}
	existing, ok := findPortForward(snapshot.PortForwards, id)
	if !ok {
		return 0, item, store.ErrNotFound
	}
	if err := validatePortForwardRequest(request, snapshot, inventory, id); err != nil {
		return 0, item, err
	}
	item = portForwardFromRequest(id, request, existing.CreatedAt, s.now().UTC())
	nextGeneration, resultErr = s.repository.UpdatePortForward(ctx, generation, item)
	return nextGeneration, item, resultErr
}

func (s *PortForwardService) Delete(ctx context.Context, generation int64, id string) (nextGeneration int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "port_forward.delete", "port_forward", id, generation, nextGeneration, resultErr)
	}()
	return s.repository.DeletePortForward(ctx, generation, id)
}

func (s *PortForwardService) validationState(ctx context.Context, targetZone domain.ZoneID) (domain.ConfigSnapshot, *domain.DockerInventory, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return domain.ConfigSnapshot{}, nil, err
	}
	if s.docker == nil {
		if targetZone == domain.ZoneDocker {
			return domain.ConfigSnapshot{}, nil, ErrDockerTargetUnavailable
		}
		return snapshot, nil, nil
	}
	inventory, err := s.docker.List(ctx)
	if err != nil {
		return domain.ConfigSnapshot{}, nil, err
	}
	return snapshot, &inventory, nil
}

func portForwardFromRequest(id string, request domain.PortForwardRequest, createdAt, updatedAt time.Time) domain.PortForward {
	return domain.PortForward{
		ID: id, Name: strings.TrimSpace(request.Name), WANInterfaceID: request.WANInterfaceID,
		Protocol: request.Protocol, ExternalPort: request.ExternalPort, TargetZone: request.TargetZone,
		TargetIP: strings.TrimSpace(request.TargetIP), TargetPort: request.TargetPort,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	}
}

func findPortForward(items []domain.PortForward, id string) (domain.PortForward, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return domain.PortForward{}, false
}
