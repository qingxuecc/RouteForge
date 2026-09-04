package service

import (
	"context"
	"errors"
	"time"

	"routeforge/internal/discovery/docker"
	"routeforge/internal/domain"
)

type DockerDiscoverer interface {
	Discover(context.Context) (domain.DockerInventory, error)
}

type DockerService struct {
	discoverer DockerDiscoverer
	now        func() time.Time
}

func NewDockerService(discoverer DockerDiscoverer) *DockerService {
	return &DockerService{discoverer: discoverer, now: time.Now}
}

func (s *DockerService) List(ctx context.Context) (domain.DockerInventory, error) {
	inventory, err := s.discoverer.Discover(ctx)
	if errors.Is(err, docker.ErrUnavailable) {
		return domain.DockerInventory{
			Available: false, Diagnostic: "Docker Engine is unavailable", ObservedAt: s.now().UTC(),
			Networks: []domain.DockerNetwork{}, Containers: []domain.DockerContainer{}, PublishedPorts: []domain.DockerPublishedPort{},
		}, nil
	}
	return inventory, err
}
