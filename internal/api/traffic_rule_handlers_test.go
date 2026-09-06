package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type trafficRuleApplicationStub struct {
	generation int64
	items      []domain.TrafficRule
	expected   int64
	id         string
	request    domain.TrafficRuleRequest
}

func (s *trafficRuleApplicationStub) List(context.Context) (int64, []domain.TrafficRule, error) {
	return s.generation, s.items, nil
}
func (s *trafficRuleApplicationStub) Create(_ context.Context, expected int64, request domain.TrafficRuleRequest) (int64, domain.TrafficRule, error) {
	s.expected, s.request = expected, request
	return expected + 1, domain.TrafficRule{ID: "rule-1", Name: request.Name}, nil
}
func (s *trafficRuleApplicationStub) Update(_ context.Context, expected int64, id string, request domain.TrafficRuleRequest) (int64, domain.TrafficRule, error) {
	s.expected, s.id, s.request = expected, id, request
	return expected + 1, domain.TrafficRule{ID: id, Name: request.Name}, nil
}
func (s *trafficRuleApplicationStub) Delete(_ context.Context, expected int64, id string) (int64, error) {
	s.expected, s.id = expected, id
	return expected + 1, nil
}

func TestTrafficRuleEndpointsUseGenerationAndTypedPayload(t *testing.T) {
	application := &trafficRuleApplicationStub{generation: 7, items: []domain.TrafficRule{{ID: "existing", Name: "Existing"}}}
	handler, _ := newTestHandler(WithTrafficRules(application))
	list := performRequest(handler, http.MethodGet, "/api/v1/firewall/rules", "", nil)
	if list.Code != http.StatusOK || list.Header().Get("ETag") != "7" || !strings.Contains(list.Body.String(), `"id":"existing"`) {
		t.Fatalf("list status=%d body=%q", list.Code, list.Body.String())
	}
	body := `{"name":"HTTPS","enabled":true,"priority":100,"family":"ipv4","protocol":"tcp","sourceZone":"wan","sourceCidr":"192.0.2.0/24","destinationZone":"device","destinationPort":443,"action":"accept"}`
	create := performRequest(handler, http.MethodPost, "/api/v1/firewall/rules", body, map[string]string{"Content-Type": "application/json", "If-Match": "7"})
	if create.Code != http.StatusCreated || application.expected != 7 || application.request.SourceZone != domain.ZoneWAN {
		t.Fatalf("create status=%d application=%#v body=%q", create.Code, application, create.Body.String())
	}
	update := performRequest(handler, http.MethodPut, "/api/v1/firewall/rules/rule-1", body, map[string]string{"Content-Type": "application/json", "If-Match": "8"})
	if update.Code != http.StatusOK || application.id != "rule-1" || application.expected != 8 {
		t.Fatalf("update status=%d application=%#v", update.Code, application)
	}
	remove := performRequest(handler, http.MethodDelete, "/api/v1/firewall/rules/rule-1", "", map[string]string{"If-Match": "9"})
	if remove.Code != http.StatusOK || application.expected != 9 {
		t.Fatalf("delete status=%d application=%#v", remove.Code, application)
	}
}
