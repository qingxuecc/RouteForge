package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

var ErrPlanInvalid = errors.New("changeset plan is invalid")
var ErrWarningsNotAcknowledged = errors.New("changeset warnings were not acknowledged")

type ChangeSetRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	CreateChangeSet(context.Context, domain.ChangeSet) error
	ChangeSet(context.Context, string) (domain.ChangeSet, error)
	LatestActiveChangeSet(context.Context) (*domain.ChangeSet, error)
}

type ChangeSetService struct {
	repository ChangeSetRepository
	audit      AuditRecorder
}

func NewChangeSetService(repository ChangeSetRepository, audit ...AuditRecorder) *ChangeSetService {
	service := &ChangeSetService{repository: repository}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

// Create freezes a validated configuration and its plan. Applying that frozen
// record is intentionally delegated to the M3 transaction coordinator.
func (s *ChangeSetService) Create(ctx context.Context, baseGeneration int64, acknowledgeWarnings bool) (item domain.ChangeSet, resultErr error) {
	defer func() { recordChangeSetAudit(s.audit, ctx, "changeset.create", item, resultErr) }()
	config, err := s.repository.Snapshot(ctx)
	if err != nil {
		return item, err
	}
	if config.Generation != baseGeneration {
		return item, store.ErrGenerationConflict
	}
	result := planner.ValidateAndPlan(config)
	if !result.Valid {
		return item, ErrPlanInvalid
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == planner.SeverityWarning && !acknowledgeWarnings {
			return item, ErrWarningsNotAcknowledged
		}
	}
	plan, err := json.Marshal(result)
	if err != nil {
		return item, err
	}
	frozenConfig, err := json.Marshal(config)
	if err != nil {
		return item, err
	}
	principal := security.PrincipalFromContext(ctx)
	item = domain.ChangeSet{ID: uuid.NewString(), BaseGeneration: baseGeneration, State: domain.ChangeSetValidated, Plan: plan, Config: frozenConfig, WarningsAcknowledged: acknowledgeWarnings, Actor: principal.Actor, CreatedAt: time.Now().UTC()}
	if err := s.repository.CreateChangeSet(ctx, item); err != nil {
		return item, err
	}
	return item, nil
}

func (s *ChangeSetService) Get(ctx context.Context, id string) (domain.ChangeSet, error) {
	return s.repository.ChangeSet(ctx, id)
}
func (s *ChangeSetService) Active(ctx context.Context) (*domain.ChangeSet, error) {
	return s.repository.LatestActiveChangeSet(ctx)
}
