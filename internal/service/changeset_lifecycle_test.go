package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/transaction"
)

type lifecycleFactory struct {
	participants []transaction.Participant
	unavailable  bool
}

func (f *lifecycleFactory) Build(context.Context, domain.ConfigSnapshot) ([]transaction.Participant, error) {
	if f.unavailable {
		return nil, errors.New("Docker target disappeared")
	}
	return f.participants, nil
}

func (f *lifecycleFactory) BuildForRestore(context.Context) ([]transaction.Participant, error) {
	return f.participants, nil
}

func TestExpiryRollbackSurvivesDockerTargetDisappearance(t *testing.T) {
	repository := executionRepository(t, "docker-lifecycle")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	factory := &lifecycleFactory{participants: []transaction.Participant{executionParticipant{name: "nftables", events: &events}}}
	execution := NewChangeSetExecutionService(repository, factory, time.Minute)
	base := time.Now().UTC()
	execution.now = func() time.Time { return base }
	if _, err := execution.Apply(context.Background(), "change-1"); err != nil {
		t.Fatal(err)
	}
	factory.unavailable = true
	// A fresh service models recovery after the RouteForge process restarts.
	restarted := NewChangeSetExecutionService(repository, factory, time.Minute)
	restarted.now = func() time.Time { return base.Add(2 * time.Minute) }
	if err := restarted.RollbackExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	item, err := repository.ChangeSet(context.Background(), "change-1")
	if err != nil || item.State != domain.ChangeSetRolledBack {
		t.Fatalf("state=%s error=%v", item.State, err)
	}
	if events[len(events)-1] != "restore:nftables" {
		t.Fatalf("events=%v", events)
	}
}
