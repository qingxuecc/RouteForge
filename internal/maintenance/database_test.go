package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"
	"routeforge/internal/domain"
	"routeforge/internal/processlock"
	"routeforge/internal/store"
)

func maintenanceDB(t *testing.T) (string, *gorm.DB, *store.SQLiteRepository) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return path, db, repository
}

func TestBackupIncludesCommittedWALAndKeepsSourceUnchanged(t *testing.T) {
	path, db, _ := maintenanceDB(t)
	for _, statement := range []string{"PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "UPDATE config_state SET generation=42"} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	backup, err := Inspect(context.Background(), path, filepath.Join(t.TempDir(), "backups"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(backup)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("backup permissions: %v %v", info, err)
	}
	copyDB, err := store.OpenSQLite(backup)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := copyDB.DB()
	defer sqlDB.Close()
	for _, candidate := range []*gorm.DB{db, copyDB} {
		var generation int
		if err := candidate.Raw("SELECT generation FROM config_state").Scan(&generation).Error; err != nil || generation != 42 {
			t.Fatalf("generation=%d err=%v", generation, err)
		}
	}
}

func TestMaintenanceBlocksUnsafeChangeSets(t *testing.T) {
	for _, state := range []domain.ChangeSetState{domain.ChangeSetApplying, domain.ChangeSetPendingConfirmation, domain.ChangeSetRollingBack, domain.ChangeSetFailed, "unknown"} {
		t.Run(string(state), func(t *testing.T) {
			path, db, repository := maintenanceDB(t)
			if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{ID: "unsafe", State: state, Config: json.RawMessage(`{}`), Plan: json.RawMessage(`{}`), CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			if state == domain.ChangeSetFailed {
				if err := db.Exec("INSERT INTO snapshots VALUES ('unsafe',0,'nftables','{}',?)", time.Now().Format(time.RFC3339Nano)).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Inspect(context.Background(), path, ""); err == nil {
				t.Fatal("unsafe state accepted")
			}
		})
	}
}

func TestMaintenanceAllowsFailureBeforeMutation(t *testing.T) {
	path, _, repository := maintenanceDB(t)
	if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{ID: "rejected", State: domain.ChangeSetFailed, Config: json.RawMessage(`{}`), Plan: json.RawMessage(`{}`), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), path, ""); err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceRefusesRunningDaemonAndUnknownDatabase(t *testing.T) {
	path, _, _ := maintenanceDB(t)
	lock, err := processlock.Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), path, ""); !errors.Is(err, processlock.ErrBusy) {
		t.Fatalf("want busy: %v", err)
	}
	lock.Close()
	unknown := filepath.Join(t.TempDir(), "unknown.db")
	if err := os.WriteFile(unknown, []byte("not sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), unknown, ""); err == nil {
		t.Fatal("invalid database accepted")
	}
	missing := filepath.Join(t.TempDir(), "missing.db")
	if _, err := Inspect(context.Background(), missing, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("maintenance created database")
	}
}

func TestBackupRejectsPublicOrSymlinkDirectory(t *testing.T) {
	path, _, _ := maintenanceDB(t)
	root := t.TempDir()
	public := filepath.Join(root, "public")
	if err := os.Mkdir(public, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), path, public); err == nil {
		t.Fatal("public backup directory accepted")
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), path, alias); err == nil {
		t.Fatal("symlink directory accepted")
	}
}
