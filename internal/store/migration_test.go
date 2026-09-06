package store

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"
)

func TestVersionedMigrationPreservesLegacyStateAndIsIdempotent(t *testing.T) {
	db := testDatabase(t, "versioned-migration")
	if err := db.Exec("CREATE TABLE config_state (id INTEGER PRIMARY KEY, generation INTEGER NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO config_state VALUES (1, 83)").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := NewSQLiteRepository(db).Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		if version, err := SchemaVersion(db); err != nil || version != CurrentSchemaVersion {
			t.Fatalf("version=%d err=%v", version, err)
		}
		var generation int
		if err := db.Raw("SELECT generation FROM config_state").Scan(&generation).Error; err != nil || generation != 83 {
			t.Fatalf("generation=%d err=%v", generation, err)
		}
	}
}

func TestSchemaOneMigratesDirectlyToCurrentSchema(t *testing.T) {
	db := testDatabase(t, "schema-one-to-current")
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := migrateV1(tx); err != nil {
			return err
		}
		return tx.Exec("PRAGMA user_version=1").Error
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE config_state SET generation = 41 WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}

	if err := NewSQLiteRepository(db).Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	version, err := SchemaVersion(db)
	if err != nil || version != CurrentSchemaVersion {
		t.Fatalf("version=%d err=%v", version, err)
	}
	var generation int
	if err := db.Raw("SELECT generation FROM config_state WHERE id = 1").Scan(&generation).Error; err != nil || generation != 41 {
		t.Fatalf("generation=%d err=%v", generation, err)
	}
}

func TestMigrationRejectsFutureSchemaWithoutDDL(t *testing.T) {
	db := testDatabase(t, "future-migration")
	if err := db.Exec("PRAGMA user_version=999").Error; err != nil {
		t.Fatal(err)
	}
	if err := NewSQLiteRepository(db).Migrate(context.Background()); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("future schema error=%v", err)
	}
	var count, version int
	db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&count)
	db.Raw("PRAGMA user_version").Scan(&version)
	if count != 0 || version != 999 {
		t.Fatalf("future schema changed: tables=%d version=%d", count, version)
	}
}

func TestFailedMigrationRollsBackDDLAndVersion(t *testing.T) {
	db := testDatabase(t, "failed-migration")
	// A malformed legacy table causes index creation to fail after earlier DDL.
	if err := db.Exec("CREATE TABLE changesets (id TEXT PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	if err := NewSQLiteRepository(db).Migrate(context.Background()); err == nil {
		t.Fatal("malformed legacy schema accepted")
	}
	var count int
	db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&count)
	version, err := SchemaVersion(db)
	if err != nil || version != 0 || count != 1 {
		t.Fatalf("partial migration persisted: tables=%d version=%d err=%v", count, version, err)
	}
}
