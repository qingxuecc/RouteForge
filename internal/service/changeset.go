package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"routeforge/internal/domain"
	"routeforge/internal/planner"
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

type ChangeSetService struct{ repository ChangeSetRepository }

func NewChangeSetService(repository ChangeSetRepository) *ChangeSetService {
	return &ChangeSetService{repository: repository}
}

// Create freezes a validated configuration and its plan. Applying that frozen
// record is intentionally delegated to the M3 transaction coordinator.
func (s *ChangeSetService) Create(ctx context.Context, baseGeneration int64, acknowledgeWarnings bool) (domain.ChangeSet, error) {
	config, err := s.repository.Snapshot(ctx)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	if config.Generation != baseGeneration {
		return domain.ChangeSet{}, store.ErrGenerationConflict
	}
	result := planner.ValidateAndPlan(config)
	if !result.Valid {
		return domain.ChangeSet{}, ErrPlanInvalid
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == planner.SeverityWarning && !acknowledgeWarnings {
			return domain.ChangeSet{}, ErrWarningsNotAcknowledged
		}
	}
	plan, err := json.Marshal(result)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	frozenConfig, err := json.Marshal(config)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	item := domain.ChangeSet{ID: uuid.NewString(), BaseGeneration: baseGeneration, State: domain.ChangeSetValidated, Plan: plan, Config: frozenConfig, WarningsAcknowledged: acknowledgeWarnings, CreatedAt: time.Now().UTC()}
	if err := s.repository.CreateChangeSet(ctx, item); err != nil {
		return domain.ChangeSet{}, err
	}
	return item, nil
}

func (s *ChangeSetService) Get(ctx context.Context, id string) (domain.ChangeSet, error) {
	return s.repository.ChangeSet(ctx, id)
}
func (s *ChangeSetService) Active(ctx context.Context) (*domain.ChangeSet, error) {
	return s.repository.LatestActiveChangeSet(ctx)
}
