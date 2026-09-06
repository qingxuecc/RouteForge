package maintenance

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

func restoreOptions(t *testing.T, target, source string) RestoreOptions {
	t.Helper()
	return RestoreOptions{Database: target, Backup: source, BackupDirectory: filepath.Join(t.TempDir(), "safety"), AcknowledgeStateOnly: true}
}

func readGeneration(t *testing.T, path string) int64 {
	t.Helper()
	db, err := openDatabase(context.Background(), path, true)
	mustDo(t, err)
	defer closeDatabase(db)
	metadata, err := databaseMetadata(db)
	mustDo(t, err)
	return metadata.Generation
}

func assertNoStage(t *testing.T, target string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(filepath.Dir(target), ".routeforge-restore-*"))
	mustDo(t, err)
	if len(paths) != 0 {
		t.Fatalf("staged files leaked: %v", paths)
	}
}

func TestRestoreMigratesLegacyRevokesSessionsAndInvalidatesPlans(t *testing.T) {
	ctx := context.Background()
	source, db, repository := maintenanceDB(t)
	mustDo(t, db.Exec("UPDATE config_state SET generation=9").Error)
	mustDo(t, db.Exec("PRAGMA user_version=0").Error)
	mustDo(t, db.Exec(`INSERT INTO management_sessions
		(id, token_hash, csrf_hash, actor, source, created_at, last_seen_at, expires_at)
		VALUES ('session','hash','csrf','admin','local','now','now','later')`).Error)
	for _, state := range []domain.ChangeSetState{domain.ChangeSetValidated, domain.ChangeSetConfirmed} {
		mustDo(t, repository.CreateChangeSet(ctx, domain.ChangeSet{ID: string(state), State: state, Plan: json.RawMessage(`{}`), Config: json.RawMessage(`{}`), CreatedAt: time.Now()}))
		mustDo(t, db.Exec("INSERT INTO snapshots VALUES (?,0,'nftables','{}','now')", string(state)).Error)
	}
	backup, err := Inspect(ctx, source, filepath.Join(t.TempDir(), "backups"))
	mustDo(t, err)
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "existing"}[existing], func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "restored.db")
			previous := int64(0)
			if existing {
				var targetDB = db
				target, targetDB, _ = maintenanceDB(t)
				mustDo(t, targetDB.Exec("UPDATE config_state SET generation=20").Error)
				mustDo(t, closeDatabase(targetDB))
				previous = 20
			}
			result, err := Restore(ctx, restoreOptions(t, target, backup))
			mustDo(t, err)
			if result.Generation != max(previous, 9)+1 || readGeneration(t, target) != result.Generation {
				t.Fatalf("result=%+v", result)
			}
			if existing {
				manifest, err := Verify(ctx, result.SafetyBackup)
				mustDo(t, err)
				if manifest.Generation != previous {
					t.Fatal("safety backup lost previous state")
				}
			} else if result.SafetyBackup != "" {
				t.Fatal("fresh restore has nonexistent safety backup")
			}
			restored, err := openDatabase(ctx, target, true)
			mustDo(t, err)
			defer closeDatabase(restored)
			version, err := store.SchemaVersion(restored)
			mustDo(t, err)
			if version != store.CurrentSchemaVersion {
				t.Fatal("legacy restore was not migrated")
			}
			var sessions, snapshots int
			mustDo(t, restored.Raw("SELECT COUNT(*) FROM management_sessions").Scan(&sessions).Error)
			mustDo(t, restored.Raw("SELECT COUNT(*) FROM snapshots").Scan(&snapshots).Error)
			if sessions != 0 || snapshots != 1 {
				t.Fatalf("sessions=%d snapshots=%d", sessions, snapshots)
			}
			repo := store.NewSQLiteRepository(restored)
			plan, err := repo.ChangeSet(ctx, "validated")
			mustDo(t, err)
			if plan.State != domain.ChangeSetFailed || plan.Failure != "invalidated by offline restore" {
				t.Fatalf("stale plan=%+v", plan)
			}
			history, err := repo.ChangeSet(ctx, "confirmed")
			mustDo(t, err)
			if history.State != domain.ChangeSetConfirmed {
				t.Fatal("terminal history changed")
			}
			audit, err := repo.AuditEvents(ctx, 10)
			mustDo(t, err)
			if len(audit) != 1 || audit[0].Action != "maintenance.restore" || *audit[0].BeforeGeneration != previous || *audit[0].AfterGeneration != result.Generation {
				t.Fatalf("audit=%+v", audit)
			}
			info, err := os.Stat(target)
			mustDo(t, err)
			if info.Mode().Perm() != 0600 {
				t.Fatal("restored state is not private")
			}
			assertNoStage(t, target)
		})
	}
	// Verify/restore never migrate or revoke sessions in the source image.
	manifest, err := Verify(ctx, backup)
	mustDo(t, err)
	if manifest.SchemaVersion != 0 || manifest.Tables["management_sessions"] != 1 {
		t.Fatal("source backup was changed")
	}
}

func TestRestorePreservesCommittedTargetWALInSafetyBackup(t *testing.T) {
	source := backupFixture(t)
	live, db, _ := maintenanceDB(t)
	for _, query := range []string{"PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "UPDATE config_state SET generation=83"} {
		mustDo(t, db.Exec(query).Error)
	}
	// Copy a quiescent fixture's main+WAL pair to simulate an exited writer
	// without checkpointing. No production backup path copies live DB files.
	target := filepath.Join(t.TempDir(), "state.db")
	for _, suffix := range []string{"", "-wal"} {
		content, err := os.ReadFile(live + suffix)
		mustDo(t, err)
		mustDo(t, os.WriteFile(target+suffix, content, 0600))
	}
	result, err := Restore(context.Background(), restoreOptions(t, target, source))
	mustDo(t, err)
	if readGeneration(t, result.SafetyBackup) != 83 || readGeneration(t, target) != 84 {
		t.Fatalf("WAL generation lost: %+v", result)
	}
	mustDo(t, noSidecars(target))
	assertNoStage(t, target)
}
