package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/transaction"
)

func TestChangeSetExecutionApplyAndConfirm(t *testing.T) {
	repository := executionRepository(t, "apply-confirm")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
		executionParticipant{name: "firewall", events: &events},
	}}, time.Minute)
	fixedNow := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return fixedNow }

	pending, err := service.Apply(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if pending.State != domain.ChangeSetPendingConfirmation || pending.ConfirmationDeadline == nil || !pending.ConfirmationDeadline.Equal(fixedNow.Add(time.Minute)) {
		t.Fatalf("pending changeset = %#v", pending)
	}
	snapshots, err := repository.ChangeSetSnapshots(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 2 || snapshots[0].Participant != "network" || snapshots[1].Participant != "firewall" {
		t.Fatalf("snapshots = %#v", snapshots)
	}
	confirmed, err := service.Confirm(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.State != domain.ChangeSetConfirmed || confirmed.ConfirmationDeadline != nil {
		t.Fatalf("confirmed changeset = %#v", confirmed)
	}
}

func TestChangeSetExecutionApplyFailureRollsBack(t *testing.T) {
	repository := executionRepository(t, "apply-rollback")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
		executionParticipant{name: "firewall", events: &events, applyErr: errors.New("boom")},
	}}, time.Minute)

	item, err := service.Apply(context.Background(), "change-1")
	if err == nil {
		t.Fatal("expected apply failure")
	}
	if item.State != domain.ChangeSetRolledBack {
		t.Fatalf("state = %q, want rolled_back", item.State)
	}
	wantLast := []string{"restore:firewall", "restore:network"}
	if len(events) < 2 || events[len(events)-2] != wantLast[0] || events[len(events)-1] != wantLast[1] {
		t.Fatalf("events = %#v", events)
	}
}

func TestChangeSetExecutionPersistsRollbackAfterRequestCancellation(t *testing.T) {
	repository := executionRepository(t, "canceled-apply-rollback")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	ctx, cancel := context.WithCancel(context.Background())
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{
			name:      "network",
			events:    &events,
			applyHook: cancel,
			applyErr:  context.Canceled,
		},
	}}, time.Minute)

	item, err := service.Apply(ctx, "change-1")
	if err == nil {
		t.Fatal("expected canceled apply failure")
	}
	if item.State != domain.ChangeSetRolledBack {
		t.Fatalf("state = %q, want rolled_back", item.State)
	}
	persisted, err := repository.ChangeSet(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if persisted.State != domain.ChangeSetRolledBack {
		t.Fatalf("persisted state = %q, want rolled_back", persisted.State)
	}
	if events[len(events)-1] != "restore:network" {
		t.Fatalf("events = %#v", events)
	}
}

func TestChangeSetExecutionRejectsUnacknowledgedFrozenWarning(t *testing.T) {
	repository := executionRepository(t, "unacknowledged-warning")
	config, err := json.Marshal(domain.ConfigSnapshot{Generation: 0})
	if err != nil {
		t.Fatal(err)
	}
	plan := json.RawMessage(`{"valid":true,"diagnostics":[{"severity":"warning","code":"risk","path":"lan","message":"risk"}]}`)
	if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{ID: "change-1", BaseGeneration: 0, State: domain.ChangeSetValidated, Plan: plan, Config: config, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
	}}, time.Minute)
	item, err := service.Apply(context.Background(), "change-1")
	if !errors.Is(err, ErrWarningsNotAcknowledged) {
		t.Fatalf("error = %v, want ErrWarningsNotAcknowledged", err)
	}
	if item.State != domain.ChangeSetFailed {
		t.Fatalf("state = %q, want failed", item.State)
	}
	if len(events) != 0 {
		t.Fatalf("events = %#v, expected no participant access", events)
	}
}
