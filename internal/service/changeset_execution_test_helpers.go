package service

import (
	"context"
	"encoding/json"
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
	name         string
	events       *[]string
	applyErr     error
	restoreErr   error
	snapshotHook func()
	snapshotErr  error
	applyHook    func()
}

func (p executionParticipant) Name() string { return p.name }
func (p executionParticipant) Snapshot(context.Context) (json.RawMessage, error) {
	*p.events = append(*p.events, "snapshot:"+p.name)
	if p.snapshotHook != nil {
		p.snapshotHook()
	}
	return json.RawMessage(`{"participant":"` + p.name + `"}`), p.snapshotErr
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
	if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{
		ID: id, BaseGeneration: 0, State: domain.ChangeSetValidated, Plan: json.RawMessage(`{"valid":true}`), Config: config, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
}
