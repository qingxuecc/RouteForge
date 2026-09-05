package maintenance

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
	"routeforge/internal/domain"
	"routeforge/internal/store"
)

func prepareRestoredState(ctx context.Context, path string, manifest Manifest, previous int64) (int64, error) {
	generation := max(previous, manifest.Generation)
	if generation == math.MaxInt64 {
		return 0, fmt.Errorf("configuration generation exhausted")
	}
	generation++
	db, err := openDatabase(ctx, path, false)
	if err != nil {
		return 0, err
	}
	defer closeDatabase(db)
	if err := store.NewSQLiteRepository(db).Migrate(ctx); err != nil {
		return 0, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		// Restoring historical sessions or executable plans would replay stale
		// authority. Retain terminal history, but revoke these pending abilities.
		for _, statement := range []string{
			"DELETE FROM management_sessions",
			"DELETE FROM snapshots WHERE changeset_id IN (SELECT id FROM changesets WHERE state='validated')",
			"UPDATE changesets SET state='failed', failure='invalidated by offline restore', session_id='', confirmation_deadline=NULL WHERE state='validated'",
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec("UPDATE config_state SET generation=? WHERE id=1", generation).Error; err != nil {
			return err
		}
		details, err := json.Marshal(map[string]any{
			"backup_sha256": manifest.SHA256, "backup_schema": manifest.SchemaVersion,
			"backup_generation": manifest.Generation, "scope": manifest.Scope,
		})
		if err != nil {
			return err
		}
		return store.NewSQLiteRepository(tx).CreateAuditEvent(ctx, domain.AuditEvent{
			ID: rand.Text(), CreatedAt: time.Now(), Actor: "local-operator", Source: "maintenance",
			Action: "maintenance.restore", ObjectType: "database", ObjectID: "routeforge",
			BeforeGeneration: &previous, AfterGeneration: &generation, Result: "success", Details: details,
		})
	})
	if err != nil {
		return 0, err
	}
	if err := checkDatabase(db); err != nil {
		return 0, err
	}
	if err := closeDatabase(db); err != nil {
		return 0, err
	}
	if err := makeStandalone(ctx, path); err != nil {
		return 0, err
	}
	return generation, nil
}

func makeStandalone(ctx context.Context, path string) error {
	db, err := openDatabase(ctx, path, false)
	if err != nil {
		return err
	}
	defer closeDatabase(db)
	var checkpoint struct{ Busy, Log, Checkpointed int }
	if err := db.Raw("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&checkpoint).Error; err != nil {
		return err
	}
	if checkpoint.Busy != 0 {
		return fmt.Errorf("SQLite checkpoint busy; close all external database users")
	}
	var mode string
	if err := db.Raw("PRAGMA journal_mode=DELETE").Scan(&mode).Error; err != nil {
		return err
	}
	if mode != "delete" {
		return fmt.Errorf("could not detach database WAL")
	}
	if err := closeDatabase(db); err != nil {
		return err
	}
	if err := noSidecars(path); err != nil {
		return err
	}
	return syncPath(path)
}
