package service

import (
	"context"
	"testing"
	"time"

	"routeforge/internal/domain"
)

type portForwardRepositoryStub struct {
	snapshot domain.ConfigSnapshot
	created  domain.PortForward
	updated  domain.PortForward
	deleted  string
}

func (s *portForwardRepositoryStub) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return s.snapshot, nil
}
func (s *portForwardRepositoryStub) CreatePortForward(_ context.Context, generation int64, item domain.PortForward) (int64, error) {
	s.created = item
	return generation + 1, nil
}
func (s *portForwardRepositoryStub) UpdatePortForward(_ context.Context, generation int64, item domain.PortForward) (int64, error) {
	s.updated = item
	return generation + 1, nil
}
func (s *portForwardRepositoryStub) DeletePortForward(_ context.Context, generation int64, id string) (int64, error) {
	s.deleted = id
	return generation + 1, nil
}

func TestPortForwardServiceCreatesLANForward(t *testing.T) {
	repository := &portForwardRepositoryStub{snapshot: portForwardConfig()}
	service := NewPortForwardService(repository, nil)
	fixedNow := time.Date(2026, 9, 4, 1, 2, 3, 0, time.UTC)
	service.now = func() time.Time { return fixedNow }
	generation, item, err := service.Create(context.Background(), 4, domain.PortForwardRequest{
		Name: " HTTPS ", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443,
		TargetZone: domain.ZoneLAN, TargetIP: " 10.10.1.50 ", TargetPort: 443,
	})
	if err != nil {
		t.Fatal(err)
	}
	if generation != 5 || item.ID == "" || item.Name != "HTTPS" || item.TargetIP != "10.10.1.50" || !item.CreatedAt.Equal(fixedNow) {
		t.Fatalf("created item = %#v, generation = %d", item, generation)
	}
}

func TestPortForwardServiceValidatesDockerPublishedTarget(t *testing.T) {
	repository := &portForwardRepositoryStub{snapshot: portForwardConfig()}
	inventory := dockerTargetInventory()
	service := NewPortForwardService(repository, zoneDockerStub{inventory})
	request := domain.PortForwardRequest{
		Name: "Web", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8080,
		TargetZone: domain.ZoneDocker, TargetIP: "172.17.0.2", TargetPort: 80,
	}
	if _, _, err := service.Create(context.Background(), 4, request); err != nil {
		t.Fatal(err)
	}
	request.TargetPort = 81
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("expected unpublished Docker target port to be rejected")
	}
}

func TestPortForwardServiceRejectsDuplicateAndOutsideLANTarget(t *testing.T) {
	config := portForwardConfig()
	config.PortForwards = []domain.PortForward{{ID: "existing", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443}}
	service := NewPortForwardService(&portForwardRepositoryStub{snapshot: config}, nil)
	request := domain.PortForwardRequest{Name: "duplicate", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443, TargetZone: domain.ZoneLAN, TargetIP: "192.168.1.5", TargetPort: 443}
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("expected duplicate WAN port to be rejected")
	}
	request.ExternalPort = 9443
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("expected outside-LAN target to be rejected")
	}
}

func TestPortForwardServiceRejectsDockerHostPortCollision(t *testing.T) {
	repository := &portForwardRepositoryStub{snapshot: portForwardConfig()}
	inventory := domain.DockerInventory{Available: true, PublishedPorts: []domain.DockerPublishedPort{{
		ContainerID: "other", HostPort: 8443, ContainerPort: 443, Protocol: "tcp", Exposure: domain.DockerExposureAllInterfaces,
	}}}
	service := NewPortForwardService(repository, zoneDockerStub{inventory})
	request := domain.PortForwardRequest{
		Name: "LAN HTTPS", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443,
		TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 443,
	}
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("expected Docker host-port collision to be rejected")
	}
}

func portForwardConfig() domain.ConfigSnapshot {
	settings := domain.DefaultNetworkSettings()
	return domain.ConfigSnapshot{
		Generation: 4, LAN: settings.LAN,
		Interfaces:   []domain.ManagedInterface{{ID: "wan-1", Purpose: domain.PurposeWAN}},
		PortForwards: []domain.PortForward{},
	}
}

func dockerTargetInventory() domain.DockerInventory {
	return domain.DockerInventory{
		Available:      true,
		Networks:       []domain.DockerNetwork{{ID: "network-1", Driver: "bridge", InterfaceName: "docker0"}},
		Containers:     []domain.DockerContainer{{ID: "container-1", Networks: []domain.DockerContainerNetwork{{NetworkID: "network-1", IPv4Address: "172.17.0.2"}}}},
		PublishedPorts: []domain.DockerPublishedPort{{ContainerID: "container-1", HostPort: 8080, ContainerPort: 80, Protocol: "tcp", Exposure: domain.DockerExposureAllInterfaces}},
	}
}
