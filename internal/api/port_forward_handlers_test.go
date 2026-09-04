package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type portForwardApplicationStub struct {
	generation int64
	items      []domain.PortForward
	expected   int64
	id         string
	request    domain.PortForwardRequest
}

func (s *portForwardApplicationStub) List(context.Context) (int64, []domain.PortForward, error) {
	return s.generation, s.items, nil
}
func (s *portForwardApplicationStub) Create(_ context.Context, expected int64, request domain.PortForwardRequest) (int64, domain.PortForward, error) {
	s.expected, s.request = expected, request
	return expected + 1, domain.PortForward{ID: "forward-1", Name: request.Name}, nil
}
func (s *portForwardApplicationStub) Update(_ context.Context, expected int64, id string, request domain.PortForwardRequest) (int64, domain.PortForward, error) {
	s.expected, s.id, s.request = expected, id, request
	return expected + 1, domain.PortForward{ID: id, Name: request.Name}, nil
}
func (s *portForwardApplicationStub) Delete(_ context.Context, expected int64, id string) (int64, error) {
	s.expected, s.id = expected, id
	return expected + 1, nil
}

func TestPortForwardEndpointsUseGenerationAndTypedPayload(t *testing.T) {
	application := &portForwardApplicationStub{generation: 7, items: []domain.PortForward{{ID: "existing", Name: "Existing"}}}
	handler, _ := newTestHandler(WithPortForwards(application))

	list := performRequest(handler, http.MethodGet, "/api/v1/port-forwards", "", nil)
	if list.Code != http.StatusOK || list.Header().Get("ETag") != "7" || !strings.Contains(list.Body.String(), `"id":"existing"`) {
		t.Fatalf("list status = %d, body = %q", list.Code, list.Body.String())
	}
	body := `{"name":"HTTPS","wanInterfaceId":"wan-1","protocol":"tcp","externalPort":8443,"targetZone":"lan","targetIp":"10.10.1.50","targetPort":443}`
	create := performRequest(handler, http.MethodPost, "/api/v1/port-forwards", body, map[string]string{"Content-Type": "application/json", "If-Match": "7"})
	if create.Code != http.StatusCreated || create.Header().Get("ETag") != "8" || application.expected != 7 || application.request.TargetZone != domain.ZoneLAN {
		t.Fatalf("create status = %d, application = %#v, body = %q", create.Code, application, create.Body.String())
	}
	update := performRequest(handler, http.MethodPut, "/api/v1/port-forwards/forward-1", body, map[string]string{"Content-Type": "application/json", "If-Match": "8"})
	if update.Code != http.StatusOK || application.id != "forward-1" || application.expected != 8 {
		t.Fatalf("update status = %d, application = %#v", update.Code, application)
	}
	remove := performRequest(handler, http.MethodDelete, "/api/v1/port-forwards/forward-1", "", map[string]string{"If-Match": "9"})
	if remove.Code != http.StatusOK || remove.Header().Get("ETag") != "10" || application.expected != 9 {
		t.Fatalf("delete status = %d, application = %#v", remove.Code, application)
	}
}
