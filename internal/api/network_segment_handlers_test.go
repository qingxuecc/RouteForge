package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type networkSegmentApplicationStub struct {
	expected int64
	item     domain.NetworkSegment
	deleteID string
}

func (s *networkSegmentApplicationStub) List(context.Context) (int64, []domain.NetworkSegment, error) {
	return 4, []domain.NetworkSegment{{ID: "lan", Kind: domain.SegmentLAN}}, nil
}

func (s *networkSegmentApplicationStub) Create(_ context.Context, expected int64, item domain.NetworkSegment) (int64, domain.NetworkSegment, error) {
	s.expected, s.item = expected, item
	return expected + 1, item, nil
}

func (s *networkSegmentApplicationStub) Update(_ context.Context, expected int64, id string, item domain.NetworkSegment) (int64, domain.NetworkSegment, error) {
	item.ID = id
	s.expected, s.item = expected, item
	return expected + 1, item, nil
}

func (s *networkSegmentApplicationStub) Delete(_ context.Context, expected int64, id string) (int64, error) {
	s.expected, s.deleteID = expected, id
	if id == "lan" {
		return 0, store.ErrDefaultSegment
	}
	return expected + 1, nil
}

func TestNetworkSegmentRoutesRequireGenerationAndProtectDefaultLAN(t *testing.T) {
	segments := &networkSegmentApplicationStub{}
	handler, _ := newTestHandler(WithNetworkSegments(segments))
	payload := `{"id":"guest","name":"Guest","kind":"guest","bridgeName":"br-guest","ipv4Cidr":"10.20.0.1/24","dhcp":{"enabled":false},"attachments":[]}`
	response := performRequest(handler, http.MethodPost, "/api/v1/network/segments", payload, map[string]string{"Content-Type": "application/json", "If-Match": `"4"`})
	if response.Code != http.StatusCreated || segments.expected != 4 || segments.item.ID != "guest" || response.Header().Get("ETag") != "5" {
		t.Fatalf("create status=%d expected=%d item=%#v body=%s", response.Code, segments.expected, segments.item, response.Body.String())
	}
	response = performRequest(handler, http.MethodDelete, "/api/v1/network/segments/lan", "", map[string]string{"If-Match": "5"})
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"default_segment"`) {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body.String())
	}
}
