package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type dockerApplicationStub struct {
	inventory domain.DockerInventory
	err       error
}

func (s dockerApplicationStub) List(context.Context) (domain.DockerInventory, error) {
	return s.inventory, s.err
}

func TestDockerServicesEndpoint(t *testing.T) {
	handler, _ := newTestHandler(WithDocker(dockerApplicationStub{inventory: domain.DockerInventory{
		Available:  true,
		Networks:   []domain.DockerNetwork{{ID: "network-1", Name: "bridge"}},
		Containers: []domain.DockerContainer{{ID: "container-1", Names: []string{"web"}}},
		PublishedPorts: []domain.DockerPublishedPort{{
			ContainerID: "container-1", ContainerName: "web", HostPort: 8080, ContainerPort: 80, Protocol: "tcp", Exposure: "all_interfaces",
		}},
	}}))
	response := performRequest(handler, http.MethodGet, "/api/v1/docker/services", "", nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"containerName":"web"`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestDockerServicesEndpointMapsDiscoveryFailure(t *testing.T) {
	handler, _ := newTestHandler(WithDocker(dockerApplicationStub{err: errors.New("malformed response")}))
	response := performRequest(handler, http.MethodGet, "/api/v1/docker/services", "", nil)
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), `"code":"docker_discovery_failed"`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}
