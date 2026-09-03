package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
)

type interfaceApplicationStub struct {
	snapshot          domain.ConfigSnapshot
	views             []domain.InterfaceView
	managedObserved   string
	managedExpected   int64
	unmanagedID       string
	unmanagedExpected int64
}

func (s *interfaceApplicationStub) List(context.Context) (domain.ConfigSnapshot, []domain.InterfaceView, error) {
	return s.snapshot, s.views, nil
}

func (s *interfaceApplicationStub) Manage(_ context.Context, expected int64, observedID string, _ domain.InterfaceConfigRequest) (int64, domain.ManagedInterface, error) {
	s.managedExpected = expected
	s.managedObserved = observedID
	return expected + 1, domain.ManagedInterface{ID: "managed-1"}, nil
}

func (s *interfaceApplicationStub) Unmanage(_ context.Context, expected int64, id string) (int64, error) {
	s.unmanagedExpected = expected
	s.unmanagedID = id
	return expected + 1, nil
}

type networkApplicationStub struct{ snapshot domain.ConfigSnapshot }

func (s *networkApplicationStub) Get(context.Context) (domain.ConfigSnapshot, error) {
	return s.snapshot, nil
}

func (s *networkApplicationStub) Save(_ context.Context, expected int64, _ domain.NetworkSettings) (int64, error) {
	return expected + 1, nil
}

func (s *networkApplicationStub) Validate(context.Context) (planner.Result, error) {
	return planner.Result{Valid: true}, nil
}

type changeSetApplicationStub struct{}

func (*changeSetApplicationStub) Create(context.Context, int64, bool) (domain.ChangeSet, error) {
	return domain.ChangeSet{ID: "change-1", State: domain.ChangeSetValidated}, nil
}

func (*changeSetApplicationStub) Get(context.Context, string) (domain.ChangeSet, error) {
	return domain.ChangeSet{ID: "change-1", State: domain.ChangeSetValidated}, nil
}

func (*changeSetApplicationStub) Active(context.Context) (*domain.ChangeSet, error) { return nil, nil }

func TestGinRouterServesStatusAndSecurityHeaders(t *testing.T) {
	handler, _ := newTestHandler()
	response := performRequest(handler, http.MethodGet, "/api/v1/status", "", nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"generation":7`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", response.Header().Get("X-Content-Type-Options"))
	}
}

func TestGinRouterBindsPathAndIfMatch(t *testing.T) {
	handler, interfaces := newTestHandler()
	headers := map[string]string{"Content-Type": "application/json", "If-Match": `"7"`}
	response := performRequest(handler, http.MethodPost, "/api/v1/interfaces/ifname:wan0/manage", `{"displayName":"WAN"}`, headers)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
	if interfaces.managedObserved != "ifname:wan0" || interfaces.managedExpected != 7 {
		t.Fatalf("observed = %q, expected generation = %d", interfaces.managedObserved, interfaces.managedExpected)
	}
	if response.Header().Get("ETag") != "8" {
		t.Fatalf("ETag = %q", response.Header().Get("ETag"))
	}
}

func TestGinRouterRequiresIfMatch(t *testing.T) {
	handler, _ := newTestHandler()
	response := performRequest(handler, http.MethodPost, "/api/v1/interfaces/ifname:wan0/manage", `{}`, map[string]string{"Content-Type": "application/json"})
	if response.Code != http.StatusPreconditionRequired || !strings.Contains(response.Body.String(), `"code":"if_match_required"`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestGinRouterPreservesSPAAndAPINotFoundBoundaries(t *testing.T) {
	handler, _ := newTestHandler(WithWebUI(testAssets()))
	deepLink := performRequest(handler, http.MethodGet, "/interfaces", "", nil)
	if deepLink.Code != http.StatusOK || !strings.Contains(deepLink.Body.String(), "RouteForge UI") {
		t.Fatalf("deep link: status = %d, body = %q", deepLink.Code, deepLink.Body.String())
	}
	unknownAPI := performRequest(handler, http.MethodGet, "/api/v1/unknown", "", nil)
	if unknownAPI.Code != http.StatusNotFound || !strings.Contains(unknownAPI.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unknown API: status = %d, body = %q", unknownAPI.Code, unknownAPI.Body.String())
	}
}

func TestGinRouterReturnsMethodNotAllowed(t *testing.T) {
	handler, _ := newTestHandler()
	response := performRequest(handler, http.MethodPost, "/api/v1/status", "", nil)
	if response.Code != http.StatusMethodNotAllowed || !strings.Contains(response.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func newTestHandler(options ...Option) (http.Handler, *interfaceApplicationStub) {
	interfaces := &interfaceApplicationStub{snapshot: domain.ConfigSnapshot{Generation: 7}}
	network := &networkApplicationStub{snapshot: domain.ConfigSnapshot{Generation: 7}}
	changesets := &changeSetApplicationStub{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(interfaces, network, changesets, &changeSetExecutionStub{}, logger, options...).Handler(), interfaces
}

func performRequest(handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
