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

func TestChangeSetExecutionAllowsOnlyOneConcurrentApply(t *testing.T) {
	repository := executionRepository(t, "concurrent-apply")
	createExecutionChangeSet(t, repository, "change-1")
	createExecutionChangeSet(t, repository, "change-2")
	started := make(chan struct{})
	release := make(chan struct{})
	events := []string{}
	execution := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{
			name:   "network",
			events: &events,
			applyHook: func() {
				close(started)
				<-release
			},
		},
	}}, time.Minute)

	firstResult := make(chan domain.ChangeSet, 1)
	firstError := make(chan error, 1)
	go func() {
		item, err := execution.Apply(context.Background(), "change-1")
		firstResult <- item
		firstError <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first ChangeSet did not begin applying")
	}
	if _, err := execution.Apply(context.Background(), "change-2"); !errors.Is(err, store.ErrActiveChangeSet) {
		t.Fatalf("second apply error = %v, want ErrActiveChangeSet", err)
	}
	close(release)
	if err := <-firstError; err != nil {
		t.Fatal(err)
	}
	if item := <-firstResult; item.State != domain.ChangeSetPendingConfirmation {
		t.Fatalf("first ChangeSet state = %q, want pending_confirmation", item.State)
	}
}

func TestChangeSetExecutionPersistsSnapshotFailureAfterClientCancellation(t *testing.T) {
	repository := executionRepository(t, "canceled-snapshot")
	createExecutionChangeSet(t, repository, "change-1")
	ctx, cancel := context.WithCancel(context.Background())
	events := []string{}
	execution := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{
			name:         "network",
			events:       &events,
			snapshotHook: cancel,
			snapshotErr:  context.Canceled,
		},
	}}, time.Minute)

	item, err := execution.Apply(ctx, "change-1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("apply error = %v, want context canceled", err)
	}
	if item.State != domain.ChangeSetFailed {
		t.Fatalf("returned state = %q, want failed", item.State)
	}
	persisted, err := repository.ChangeSet(context.Background(), "change-1")
	if err != nil {
		t.Fatal(err)
	}
	if persisted.State != domain.ChangeSetFailed {
		t.Fatalf("persisted state = %q, want failed", persisted.State)
	}
}
