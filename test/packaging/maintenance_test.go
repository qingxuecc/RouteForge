//go:build linux && m51packaging

package packaging_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"routeforge/internal/store"
)

func TestPackagedMaintenanceRestore(t *testing.T) {
	packages := os.Getenv("ROUTEFORGE_M51_PACKAGES")
	if packages == "" {
		t.Skip("run scripts/test-m51-packaging.sh")
	}
	if os.Geteuid() == 0 {
		t.Fatal("packaging tests must not run as root")
	}
	lab := newPackageLab(t, packages)
	lab.dpkg(true, "--install", lab.packagePath("0.5.0~test2"))
	config, err := os.ReadFile(lab.path("etc/default/routeforge"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenSQLite(lab.database())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.NewSQLiteRepository(db).Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE config_state SET generation=11").Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.Close()
	directory := filepath.Join(lab.root, "maintenance-backups")
	output := lab.command(lab.binary(), "maintenance", "backup", "-database", lab.database(), "-backup-directory", directory)
	backup := strings.TrimSpace(strings.TrimPrefix(output, "Database backup:"))
	lab.command(lab.binary(), "maintenance", "verify", "-backup", backup)
	output = lab.command(lab.binary(), "maintenance", "restore", "-database", lab.database(), "-backup", backup, "-backup-directory", directory, "-acknowledge-state-only")
	if !strings.Contains(output, "generation=12") || !strings.Contains(output, "Pre-restore safety backup:") {
		t.Fatal(output)
	}
	lab.command(lab.binary(), "maintenance", "check", "-database", lab.database())
	after, err := os.ReadFile(lab.path("etc/default/routeforge"))
	if err != nil || string(after) != string(config) {
		t.Fatal("restore changed non-database configuration")
	}
	lab.requireAbsent("etc/routeforge/admin.token")
	lab.requireAbsent("etc/systemd/system/multi-user.target.wants/routeforge.service")
}
