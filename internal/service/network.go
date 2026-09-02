package service

import (
	"context"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
)

type NetworkRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	UpdateNetworkSettings(context.Context, int64, domain.NetworkSettings) (int64, error)
}

type NetworkService struct{ repository NetworkRepository }

func NewNetworkService(repository NetworkRepository) *NetworkService {
	return &NetworkService{repository: repository}
}

func (s *NetworkService) Get(ctx context.Context) (domain.ConfigSnapshot, error) {
	return s.repository.Snapshot(ctx)
}

// Save stores a draft only. It never calls a network backend; the future
// ChangeSet executor is the only code allowed to alter the host.
func (s *NetworkService) Save(ctx context.Context, generation int64, settings domain.NetworkSettings) (int64, error) {
	return s.repository.UpdateNetworkSettings(ctx, generation, settings)
}

func (s *NetworkService) Validate(ctx context.Context) (planner.Result, error) {
	config, err := s.repository.Snapshot(ctx)
	if err != nil {
		return planner.Result{}, err
	}
	return planner.ValidateAndPlan(config), nil
}
