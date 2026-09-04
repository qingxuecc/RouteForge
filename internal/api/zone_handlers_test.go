package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type zoneApplicationStub struct {
	overview domain.ZoneOverview
	err      error
}

func (s zoneApplicationStub) List(context.Context) (domain.ZoneOverview, error) {
	return s.overview, s.err
}

func TestZonesEndpointReturnsEffectivePolicy(t *testing.T) {
	handler, _ := newTestHandler(WithZones(zoneApplicationStub{overview: domain.ZoneOverview{
		Generation:      12,
		Zones:           []domain.Zone{{ID: domain.ZoneDocker, Name: "Docker", Members: []domain.ZoneMember{}}},
		ForwardPolicies: domain.DefaultZoneForwardPolicies(),
		Ownership:       domain.DefaultFirewallOwnership(),
	}}))
	response := performRequest(handler, http.MethodGet, "/api/v1/zones", "", nil)
	if response.Code != http.StatusOK || response.Header().Get("ETag") != "12" || !strings.Contains(response.Body.String(), `"destination":"docker","action":"drop"`) {
		t.Fatalf("status = %d, ETag = %q, body = %q", response.Code, response.Header().Get("ETag"), response.Body.String())
	}
}

func TestZonesEndpointMapsDiscoveryFailure(t *testing.T) {
	handler, _ := newTestHandler(WithZones(zoneApplicationStub{err: errors.New("discovery failed")}))
	response := performRequest(handler, http.MethodGet, "/api/v1/zones", "", nil)
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), `"code":"zone_discovery_failed"`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}
