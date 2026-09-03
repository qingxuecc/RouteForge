package audit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

type repositoryStub struct {
	event domain.AuditEvent
	err   error
}

func (r *repositoryStub) CreateAuditEvent(_ context.Context, event domain.AuditEvent) error {
	r.event = event
	return r.err
}

func (*repositoryStub) AuditEvents(context.Context, int) ([]domain.AuditEvent, error) {
	return nil, nil
}

func TestRecorderAddsPrincipalAndRedactsSecrets(t *testing.T) {
	repository := &repositoryStub{}
	recorder := NewRecorder(repository, nil)
	ctx := security.WithPrincipal(context.Background(), security.Principal{
		Actor: "admin", Source: "127.0.0.1", RequestID: "request-1",
	})
	recorder.Record(ctx, domain.AuditEvent{
		Action: "changeset.apply", ObjectType: "changeset", ObjectID: "change-1", Result: "failure",
		Details: json.RawMessage(`{"token":"plain-token","nested":{"pppoePassword":"plain-password"},"message":"authorization: bearer-secret"}`),
	})

	event := repository.event
	if event.ID == "" || event.CreatedAt.IsZero() || event.Actor != "admin" || event.Source != "127.0.0.1" || event.RequestID != "request-1" {
		t.Fatalf("event metadata = %#v", event)
	}
	details := string(event.Details)
	if details == "" || strings.Contains(details, "plain-token") || strings.Contains(details, "plain-password") || strings.Contains(details, "bearer-secret") {
		t.Fatalf("unredacted details = %s", details)
	}
}

func TestRecorderFailureDoesNotEscape(t *testing.T) {
	recorder := NewRecorder(&repositoryStub{err: errors.New("database password=secret unavailable")}, nil)
	recorder.Record(context.Background(), domain.AuditEvent{Action: "rollback", Result: "failure"})
}
