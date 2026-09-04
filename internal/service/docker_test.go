package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	dockerdiscovery "routeforge/internal/discovery/docker"
	"routeforge/internal/domain"
)

type dockerDiscovererStub struct {
	inventory domain.DockerInventory
	err       error
}

func (s dockerDiscovererStub) Discover(context.Context) (domain.DockerInventory, error) {
	return s.inventory, s.err
}

func TestDockerServiceReturnsUnavailableAsObservableState(t *testing.T) {
	service := NewDockerService(dockerDiscovererStub{err: fmt.Errorf("%w: socket missing", dockerdiscovery.ErrUnavailable)})
	fixedNow := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return fixedNow }
	inventory, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if inventory.Available || inventory.Diagnostic == "" || !inventory.ObservedAt.Equal(fixedNow) || inventory.Networks == nil || inventory.Containers == nil || inventory.PublishedPorts == nil {
		t.Fatalf("inventory = %#v", inventory)
	}
}
