package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type changeSetExecutionStub struct {
	action     string
	id         string
	contextErr error
	result     domain.ChangeSet
	err        error
}

func (s *changeSetExecutionStub) Apply(ctx context.Context, id string) (domain.ChangeSet, error) {
	return s.execute(ctx, id, "apply")
}

func (s *changeSetExecutionStub) Confirm(ctx context.Context, id string) (domain.ChangeSet, error) {
	return s.execute(ctx, id, "confirm")
}

func (s *changeSetExecutionStub) Rollback(ctx context.Context, id string) (domain.ChangeSet, error) {
	return s.execute(ctx, id, "rollback")
}

func (s *changeSetExecutionStub) execute(ctx context.Context, id, action string) (domain.ChangeSet, error) {
	s.action = action
	s.id = id
	s.contextErr = ctx.Err()
	return s.result, s.err
}

func TestChangeSetExecutionRoutes(t *testing.T) {
	tests := []struct {
		path   string
		action string
		state  domain.ChangeSetState
	}{
		{path: "/api/v1/changesets/change-1/apply", action: "apply", state: domain.ChangeSetPendingConfirmation},
		{path: "/api/v1/changesets/change-1/confirm", action: "confirm", state: domain.ChangeSetConfirmed},
		{path: "/api/v1/changesets/change-1/rollback", action: "rollback", state: domain.ChangeSetRolledBack},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			execution := &changeSetExecutionStub{result: domain.ChangeSet{ID: "change-1", State: test.state}}
			response := performRequest(handlerWithExecution(execution), http.MethodPost, test.path, "", nil)
			if response.Code != http.StatusOK || execution.action != test.action || execution.id != "change-1" {
				t.Fatalf("status=%d action=%q id=%q body=%q", response.Code, execution.action, execution.id, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), `"state":"`+string(test.state)+`"`) {
				t.Fatalf("body = %q", response.Body.String())
			}
		})
	}
}

func TestChangeSetExecutionRouteMapsStateConflict(t *testing.T) {
	execution := &changeSetExecutionStub{err: store.ErrChangeSetStateConflict}
	response := performRequest(handlerWithExecution(execution), http.MethodPost, "/api/v1/changesets/change-1/apply", "", nil)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"changeset_state_conflict"`) {
		t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestChangeSetExecutionRouteReturnsFailedState(t *testing.T) {
	execution := &changeSetExecutionStub{
		result: domain.ChangeSet{ID: "change-1", State: domain.ChangeSetRolledBack},
		err:    errors.New("health check failed"),
	}
	response := performRequest(handlerWithExecution(execution), http.MethodPost, "/api/v1/changesets/change-1/apply", "", nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"changeset_execution_failed"`) || !strings.Contains(response.Body.String(), `"state":"rolled_back"`) {
		t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestChangeSetExecutionRouteForwardsClientCancellation(t *testing.T) {
	execution := &changeSetExecutionStub{err: context.Canceled}
	handler := handlerWithExecution(execution)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/changesets/change-1/apply", nil).WithContext(ctx)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if !errors.Is(execution.contextErr, context.Canceled) {
		t.Fatalf("execution context error = %v, want context canceled", execution.contextErr)
	}
}

func handlerWithExecution(execution changeSetExecutionApplication) http.Handler {
	interfaces := &interfaceApplicationStub{snapshot: domain.ConfigSnapshot{Generation: 7}}
	network := &networkApplicationStub{snapshot: domain.ConfigSnapshot{Generation: 7}}
	changesets := &changeSetApplicationStub{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(interfaces, network, changesets, execution, logger).Handler()
}
