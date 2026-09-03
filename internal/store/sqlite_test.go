package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func TestCreatePreservesStaticWANResolverConfiguration(t *testing.T) {
	repository := testRepository(t, "routeforge-store-test")
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, err := repository.Create(context.Background(), 0, domain.ManagedInterface{ID: "wan-1", DisplayName: "WAN", PermanentMAC: "02:00:00:00:00:01", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4Static, CIDR: "192.168.1.2/24", Gateway: "192.168.1.1", DNS: []string{"1.1.1.1", "8.8.8.8"}}, DefaultRoute: true, MTU: 1500, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := repository.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Interfaces[0].IPv4.DNS; len(got) != 2 || got[0] != "1.1.1.1" {
		t.Fatalf("DNS = %#v", got)
	}
}

func TestLatestActiveChangeSetReturnsNilWhenEmpty(t *testing.T) {
	repository := testRepository(t, "routeforge-empty-changeset-test")
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	item, err := repository.LatestActiveChangeSet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if item != nil {
		t.Fatalf("active changeset = %#v, want nil", item)
	}
}

func TestMigrateAddsWarningAcknowledgementToExistingChangeSets(t *testing.T) {
	db := testDatabase(t, "routeforge-migration-test")
	if err := db.Exec(`CREATE TABLE changesets (
		id TEXT PRIMARY KEY, base_generation INTEGER NOT NULL, state TEXT NOT NULL,
		plan TEXT NOT NULL, config TEXT NOT NULL, created_at TEXT NOT NULL,
		confirmation_deadline TEXT, failure TEXT NOT NULL DEFAULT ''
	)`).Error; err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	if err := db.Exec(
		`INSERT INTO changesets(id, base_generation, state, plan, config, created_at, failure) VALUES(?,?,?,?,?,?,?)`,
		"legacy-change", 0, domain.ChangeSetValidated, `{}`, `{}`, created.Format(time.RFC3339Nano), "",
	).Error; err != nil {
		t.Fatal(err)
	}
	repository := NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	var columns int
	if err := db.Raw(`SELECT COUNT(*) FROM pragma_table_info('changesets') WHERE name = 'warnings_acknowledged'`).Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	if columns != 1 {
		t.Fatalf("warnings_acknowledged columns = %d, want 1", columns)
	}
	item, err := repository.ChangeSet(context.Background(), "legacy-change")
	if err != nil {
		t.Fatal(err)
	}
	if item.WarningsAcknowledged || !item.CreatedAt.Equal(created) {
		t.Fatalf("legacy changeset = %#v", item)
	}
}

func TestChangeSetLifecycleAndSnapshots(t *testing.T) {
	repository := testRepository(t, "routeforge-changeset-lifecycle-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC()
	item := domain.ChangeSet{ID: "change-1", BaseGeneration: 0, State: domain.ChangeSetValidated, Plan: json.RawMessage(`{"valid":true}`), Config: json.RawMessage(`{"generation":0}`), WarningsAcknowledged: true, CreatedAt: created}
	if err := repository.CreateChangeSet(ctx, item); err != nil {
		t.Fatal(err)
	}
	storedItem, err := repository.ChangeSet(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !storedItem.WarningsAcknowledged {
		t.Fatal("warning acknowledgement was not preserved")
	}
	claimed, err := repository.ClaimChangeSetForApply(ctx, item.ID, "admin", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed.State != domain.ChangeSetApplying {
		t.Fatalf("state = %q, want applying", claimed.State)
	}
	if claimed.Actor != "admin" || claimed.SessionID != "session-1" {
		t.Fatalf("claim actor/session = %q/%q", claimed.Actor, claimed.SessionID)
	}
	snapshots := []domain.ChangeSetSnapshot{
		{Participant: "networkmanager", Content: json.RawMessage(`{"profiles":[]}`)},
		{Participant: "nftables", Content: json.RawMessage(`{"tables":[]}`)},
	}
	if err := repository.SaveChangeSetSnapshots(ctx, item.ID, snapshots); err != nil {
		t.Fatal(err)
	}
	stored, err := repository.ChangeSetSnapshots(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2 || stored[0].Participant != "networkmanager" || stored[1].Position != 1 {
		t.Fatalf("snapshots = %#v", stored)
	}
	deadline := time.Now().UTC().Add(time.Minute)
	pending, err := repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetApplying, domain.ChangeSetPendingConfirmation, &deadline, "")
	if err != nil {
		t.Fatal(err)
	}
	if pending.State != domain.ChangeSetPendingConfirmation || pending.ConfirmationDeadline == nil {
		t.Fatalf("pending changeset = %#v", pending)
	}
	if _, err := repository.UpdateNetworkSettings(ctx, 0, domain.DefaultNetworkSettings()); !errors.Is(err, ErrActiveChangeSet) {
		t.Fatalf("editing error = %v, want ErrActiveChangeSet", err)
	}
	confirmed, err := repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetPendingConfirmation, domain.ChangeSetConfirmed, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.State != domain.ChangeSetConfirmed || confirmed.ConfirmationDeadline != nil {
		t.Fatalf("confirmed changeset = %#v", confirmed)
	}
	if generation, err := repository.UpdateNetworkSettings(ctx, 0, domain.DefaultNetworkSettings()); err != nil || generation != 1 {
		t.Fatalf("generation = %d, error = %v", generation, err)
	}
}

func TestClaimChangeSetRejectsAnotherActiveChangeSet(t *testing.T) {
	repository := testRepository(t, "routeforge-active-changeset-test")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"change-1", "change-2"} {
		if err := repository.CreateChangeSet(ctx, domain.ChangeSet{ID: id, BaseGeneration: 0, State: domain.ChangeSetValidated, Plan: json.RawMessage(`{}`), Config: json.RawMessage(`{}`), CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repository.ClaimChangeSetForApply(ctx, "change-1", "admin", "session-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ClaimChangeSetForApply(ctx, "change-2", "admin", "session-1"); !errors.Is(err, ErrActiveChangeSet) {
		t.Fatalf("error = %v, want ErrActiveChangeSet", err)
	}
}

func testRepository(t *testing.T, name string) *SQLiteRepository {
	t.Helper()
	return NewSQLiteRepository(testDatabase(t, name))
}

func testDatabase(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := OpenSQLite("file:" + name + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}
