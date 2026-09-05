package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/processlock"
)

func TestRestoreRefusesUnsafeTargetsWithoutReplacingThem(t *testing.T) {
	source := backupFixture(t)
	for _, scenario := range []string{"applying", "pending_confirmation", "rolling_back", "failed", "unknown", "future", "corrupt", "overflow", "same-file", "symlink", "sidecar-symlink", "no-ack", "public-backup-directory", "cancelled", "running"} {
		t.Run(scenario, func(t *testing.T) {
			target, db, repo := maintenanceDB(t)
			mustDo(t, db.Exec("UPDATE config_state SET generation=19").Error)
			options := restoreOptions(t, target, source)
			ctx := context.Background()
			switch scenario {
			case "applying", "pending_confirmation", "rolling_back", "failed", "unknown":
				mustDo(t, repo.CreateChangeSet(ctx, domain.ChangeSet{ID: "unsafe", State: domain.ChangeSetState(scenario), Plan: json.RawMessage(`{}`), Config: json.RawMessage(`{}`), CreatedAt: time.Now()}))
				if scenario == "failed" {
					mustDo(t, db.Exec("INSERT INTO snapshots VALUES ('unsafe',0,'nftables','{}','now')").Error)
				}
			case "future":
				mustDo(t, db.Exec("PRAGMA user_version=999").Error)
			case "overflow":
				mustDo(t, db.Exec("UPDATE config_state SET generation=?", int64(math.MaxInt64)).Error)
			case "same-file":
				options.Backup = target
			case "no-ack":
				options.AcknowledgeStateOnly = false
			case "public-backup-directory":
				mustDo(t, os.Mkdir(options.BackupDirectory, 0755))
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "running":
				lock, err := processlock.Acquire(target)
				mustDo(t, err)
				defer lock.Close()
			}
			mustDo(t, closeDatabase(db))
			if scenario == "corrupt" {
				mustDo(t, os.WriteFile(target, []byte("not sqlite"), 0600))
			}
			if scenario == "symlink" {
				options.Database = target + ".alias"
				mustDo(t, os.Symlink(target, options.Database))
			}
			if scenario == "sidecar-symlink" {
				mustDo(t, os.Symlink(source, target+"-wal"))
			}
			before, err := os.ReadFile(target)
			mustDo(t, err)
			if _, err := Restore(ctx, options); err == nil {
				t.Fatal("unsafe restore accepted")
			}
			after, err := os.ReadFile(target)
			mustDo(t, err)
			if string(before) != string(after) {
				t.Fatal("refusal changed original database")
			}
			assertNoStage(t, target)
		})
	}
}

func TestRestoreRejectsUnsafeSourceDespiteValidChecksum(t *testing.T) {
	for _, state := range []domain.ChangeSetState{domain.ChangeSetApplying, domain.ChangeSetPendingConfirmation, domain.ChangeSetRollingBack, domain.ChangeSetFailed, "unknown"} {
		t.Run(string(state), func(t *testing.T) {
			_, db, repo := maintenanceDB(t)
			ctx := context.Background()
			mustDo(t, repo.CreateChangeSet(ctx, domain.ChangeSet{ID: "unsafe", State: state, Plan: json.RawMessage(`{}`), Config: json.RawMessage(`{}`), CreatedAt: time.Now()}))
			if state == domain.ChangeSetFailed {
				mustDo(t, db.Exec("INSERT INTO snapshots VALUES ('unsafe',0,'nftables','{}','now')").Error)
			}
			// Test-only bypass of Inspect's safety guard, modeling a supplied image.
			source, err := backup(db, filepath.Join(t.TempDir(), "backups"))
			mustDo(t, err)
			target := filepath.Join(t.TempDir(), "target.db")
			if _, err := Restore(ctx, restoreOptions(t, target, source)); err == nil {
				t.Fatal("unsafe source accepted")
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatal("failed restore created target")
			}
			assertNoStage(t, target)
		})
	}
}

func TestFailedSwapRetainsOriginalAndVerifiedSafetyBackup(t *testing.T) {
	target, db, _ := maintenanceDB(t)
	mustDo(t, db.Exec("UPDATE config_state SET generation=21").Error)
	mustDo(t, closeDatabase(db))
	options := restoreOptions(t, target, backupFixture(t))
	injected := errors.New("injected rename failure")
	result, err := restore(context.Background(), options, func(string, string) error { return injected })
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	manifest, err := Verify(context.Background(), result.SafetyBackup)
	mustDo(t, err)
	if readGeneration(t, target) != 21 || manifest.Generation != 21 {
		t.Fatal("failed swap damaged original or safety backup")
	}
	assertNoStage(t, target)
}

func TestVerifyRejectsForeignKeyCorruption(t *testing.T) {
	_, db, _ := maintenanceDB(t)
	mustDo(t, db.Exec("PRAGMA foreign_keys=OFF").Error)
	mustDo(t, db.Exec("INSERT INTO snapshots VALUES ('missing',0,'nftables','{}','now')").Error)
	path, err := backup(db, filepath.Join(t.TempDir(), "backups"))
	mustDo(t, err)
	if _, err := Verify(context.Background(), path); err == nil {
		t.Fatal("orphan snapshot accepted")
	}
}

func TestRestoreRejectsMalformedConfiguration(t *testing.T) {
	_, db, _ := maintenanceDB(t)
	mustDo(t, db.Exec("UPDATE network_settings SET content='broken JSON'").Error)
	source, err := backup(db, filepath.Join(t.TempDir(), "backups"))
	mustDo(t, err)
	target := filepath.Join(t.TempDir(), "target.db")
	if _, err := Restore(context.Background(), restoreOptions(t, target, source)); err == nil {
		t.Fatal("malformed configuration accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("failed restore created target")
	}
	assertNoStage(t, target)
}

func TestRestoreMigrationFailureLeavesOriginalUntouched(t *testing.T) {
	_, db, _ := maintenanceDB(t)
	for _, query := range []string{"PRAGMA user_version=0", "DROP INDEX changesets_state_created", "ALTER TABLE changesets RENAME COLUMN created_at TO legacy_time"} {
		mustDo(t, db.Exec(query).Error)
	}
	source, err := backup(db, filepath.Join(t.TempDir(), "backups"))
	mustDo(t, err)
	target, original, _ := maintenanceDB(t)
	mustDo(t, closeDatabase(original))
	before, err := os.ReadFile(target)
	mustDo(t, err)
	if _, err := Restore(context.Background(), restoreOptions(t, target, source)); err == nil {
		t.Fatal("failed migration accepted")
	}
	after, err := os.ReadFile(target)
	mustDo(t, err)
	if string(before) != string(after) {
		t.Fatal("migration failure changed original database")
	}
	assertNoStage(t, target)
}
