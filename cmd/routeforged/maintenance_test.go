package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"routeforge/internal/store"
)

func TestMaintenanceBackupVerifyAndRestoreCommands(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "source.db")
	db, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.NewSQLiteRepository(db).Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.Close()
	var output bytes.Buffer
	if err := runMaintenance([]string{"backup", "-database", path, "-backup-directory", filepath.Join(directory, "backups")}, &output); err != nil {
		t.Fatal(err)
	}
	backup := strings.TrimSpace(strings.TrimPrefix(output.String(), "Database backup:"))
	if _, err := os.Stat(backup + ".json"); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := runMaintenance([]string{"verify", "-backup", backup}, &output); err != nil || !strings.Contains(output.String(), "Verified SQLite-only") {
		t.Fatalf("%s %v", output.String(), err)
	}
	target := filepath.Join(directory, "target.db")
	args := []string{"restore", "-database", target, "-backup", backup, "-backup-directory", filepath.Join(directory, "safety")}
	if err := runMaintenance(args, &output); err == nil {
		t.Fatal("restore accepted without acknowledgement")
	}
	output.Reset()
	if err := runMaintenance(append(args, "-acknowledge-state-only"), &output); err != nil || !strings.Contains(output.String(), "generation=1") {
		t.Fatalf("%s %v", output.String(), err)
	}
	for _, args := range [][]string{{"verify"}, {"restore"}, {"check", "-timeout", "0s"}, {"check", "unexpected"}} {
		if err := runMaintenance(args, &output); err == nil {
			t.Fatalf("invalid args accepted: %v", args)
		}
	}
}
