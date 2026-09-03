package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/store"
	"routeforge/internal/transaction"
)

func TestChangeSetExecutionExplicitRollback(t *testing.T) {
	repository := executionRepository(t, "explicit-rollback")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events}, executionParticipant{name: "firewall", events: &events},
	}}, time.Minute)
	if _, err := service.Apply(context.Background(), "change-1"); err != nil {
		t.Fatal(err)
	}
	rolledBack, err := service.Rollback(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if rolledBack.State != domain.ChangeSetRolledBack {
		t.Fatalf("state = %q, want rolled_back", rolledBack.State)
	}
	if events[len(events)-2] != "restore:firewall" || events[len(events)-1] != "restore:network" {
		t.Fatalf("events = %#v", events)
	}
}

func TestChangeSetExecutionRollsBackExpiredPendingChangeSet(t *testing.T) {
	repository := executionRepository(t, "expired-rollback")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
	}}, time.Minute)
	base := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return base }
	if _, err := service.Apply(context.Background(), "change-1"); err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return base.Add(61 * time.Second) }
	if err := service.RollbackExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	item, err := repository.ChangeSet(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if item.State != domain.ChangeSetRolledBack {
		t.Fatalf("state = %q, want rolled_back", item.State)
	}
	if events[len(events)-1] != "restore:network" {
		t.Fatalf("events = %#v", events)
	}
}

func TestChangeSetExecutionRejectsLateConfirmationAndRollsBack(t *testing.T) {
	repository := executionRepository(t, "late-confirmation")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
	}}, time.Minute)
	base := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return base }
	if _, err := service.Apply(context.Background(), "change-1"); err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return base.Add(time.Minute) }
	item, err := service.Confirm(context.Background(), "change-1")
	if !errors.Is(err, store.ErrConfirmationExpired) {
		t.Fatalf("error = %v, want ErrConfirmationExpired", err)
	}
	if item.State != domain.ChangeSetRolledBack {
		t.Fatalf("state = %q, want rolled_back", item.State)
	}
	if events[len(events)-1] != "restore:network" {
		t.Fatalf("events = %#v", events)
	}
}
