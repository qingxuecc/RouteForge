package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/store"
	"routeforge/internal/transaction"
)

type executionFactory struct{ participants []transaction.Participant }

func (f executionFactory) Build(context.Context, domain.ConfigSnapshot) ([]transaction.Participant, error) {
	return f.participants, nil
}

type executionParticipant struct {
	name       string
	events     *[]string
	applyErr   error
	restoreErr error
	applyHook  func()
}

func (p executionParticipant) Name() string { return p.name }
func (p executionParticipant) Snapshot(context.Context) (json.RawMessage, error) {
	*p.events = append(*p.events, "snapshot:"+p.name)
	return json.RawMessage(`{"participant":"` + p.name + `"}`), nil
}
func (p executionParticipant) Apply(context.Context) error {
	*p.events = append(*p.events, "apply:"+p.name)
	if p.applyHook != nil {
		p.applyHook()
	}
	return p.applyErr
}
func (p executionParticipant) Health(context.Context) error {
	*p.events = append(*p.events, "health:"+p.name)
	return nil
}
func (p executionParticipant) Restore(context.Context, json.RawMessage) error {
	*p.events = append(*p.events, "restore:"+p.name)
	return p.restoreErr
}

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

func TestChangeSetExecutionExplicitRollback(t *testing.T) {
	repository := executionRepository(t, "explicit-rollback")
	createExecutionChangeSet(t, repository, "change-1")
	events := []string{}
	service := NewChangeSetExecutionService(repository, executionFactory{participants: []transaction.Participant{
		executionParticipant{name: "network", events: &events},
		executionParticipant{name: "firewall", events: &events},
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

func executionRepository(t *testing.T, name string) *store.SQLiteRepository {
	t.Helper()
	db, err := store.OpenSQLite("file:routeforge-execution-" + name + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return repository
}

func createExecutionChangeSet(t *testing.T, repository *store.SQLiteRepository, id string) {
	t.Helper()
	config, err := json.Marshal(domain.ConfigSnapshot{Generation: 0})
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{ID: id, BaseGeneration: 0, State: domain.ChangeSetValidated, Plan: json.RawMessage(`{"valid":true}`), Config: config, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
}
