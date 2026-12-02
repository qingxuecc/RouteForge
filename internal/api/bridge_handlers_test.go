package api

import (
	"context"
	"net/http"
	"testing"

	"routeforge/internal/domain"
)

type bridgeApplicationStub struct {
	expected int64
	ifname   string
	request  domain.BridgeAdoptionRequest
}

func (s *bridgeApplicationStub) List(context.Context) (int64, []domain.BridgeCandidate, error) {
	return 7, []domain.BridgeCandidate{{Observed: domain.ObservedBridge{IfName: "br-lan"}, Adoptable: true}}, nil
}

func (s *bridgeApplicationStub) Adopt(_ context.Context, expected int64, ifname string, request domain.BridgeAdoptionRequest) (int64, domain.NetworkSegment, error) {
	s.expected, s.ifname, s.request = expected, ifname, request
	return expected + 1, domain.NetworkSegment{ID: request.SegmentID, BridgeName: ifname}, nil
}

func TestBridgeRoutesExposeDiscoveryAndRequireGenerationForAdoption(t *testing.T) {
	bridges := &bridgeApplicationStub{}
	handler, _ := newTestHandler(WithBridges(bridges))
	response := performRequest(handler, http.MethodGet, "/api/v1/network/bridges", "", nil)
	if response.Code != http.StatusOK || response.Header().Get("ETag") != "7" {
		t.Fatalf("list status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	payload := `{"segmentId":"lan","name":"LAN","kind":"lan","ipv4Cidr":"10.10.1.1/24","dhcp":{"enabled":false,"lease":"12h","domain":"lan","upstreamDns":[]}}`
	response = performRequest(handler, http.MethodPost, "/api/v1/network/bridges/br-lan/adopt", payload, map[string]string{"Content-Type": "application/json", "If-Match": "7"})
	if response.Code != http.StatusOK || bridges.expected != 7 || bridges.ifname != "br-lan" || bridges.request.SegmentID != "lan" {
		t.Fatalf("adopt status=%d stub=%#v body=%s", response.Code, bridges, response.Body.String())
	}
}
