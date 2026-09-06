//go:build linux && m51packaging

package packaging_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

func TestDebianPackageLifecycle(t *testing.T) {
	packages := os.Getenv("ROUTEFORGE_M51_PACKAGES")
	if packages == "" {
		t.Skip("run scripts/test-m51-packaging.sh")
	}
	if os.Geteuid() == 0 {
		t.Fatal("packaging tests must not run as root")
	}
	lab := newPackageLab(t, packages)
	contents := strings.Split(lab.command("dpkg-deb", "--contents", lab.packagePath("0.5.0~test1")), "\n")
	if !strings.HasPrefix(contents[0], "drwxr-xr-x root/root") {
		t.Fatal("package root must be root-owned mode 0755")
	}
	listing := strings.Join(contents, "\n")
	for _, documentation := range []string{
		"usr/share/doc/routeforge/LICENSE",
		"usr/share/doc/routeforge/NOTICE",
		"usr/share/doc/routeforge/THIRD_PARTY_NOTICES.md",
		"usr/share/doc/routeforge/RELEASE_VERIFICATION.md",
		"usr/share/doc/routeforge/copyright",
	} {
		if !strings.Contains(listing, documentation) {
			t.Fatalf("package is missing %s", documentation)
		}
	}
	lab.dpkg(true, "--install", lab.packagePath("0.5.0~test1"))
	if got := lab.command(lab.binary(), "-version"); !strings.Contains(got, "0.5.0~test1") {
		t.Fatal(got)
	}
	lab.requireAbsent("etc/routeforge/admin.token")
	lab.validateUnit()
	lab.requireAbsent("etc/systemd/system/multi-user.target.wants/routeforge.service")
	lab.command("systemctl", "--root="+lab.root, "enable", "routeforge.service")
	stop := lab.startAndProbe()
	legacyToken := "legacy-bootstrap-token-with-at-least-32-characters\n"
	if err := os.WriteFile(lab.path("etc/routeforge/admin.token"), []byte(legacyToken), 0o600); err != nil {
		t.Fatal(err)
	}
	lab.dpkg(false, "--install", lab.packagePath("0.5.0~test2"))
	lab.dpkg(false, "--remove", "routeforge")
	stop()

	db, err := store.OpenSQLite(lab.database())
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	repository := store.NewSQLiteRepository(db)
	if err := db.Exec("UPDATE config_state SET generation=77").Error; err != nil {
		t.Fatal(err)
	}
	for _, state := range []domain.ChangeSetState{domain.ChangeSetApplying, domain.ChangeSetPendingConfirmation, domain.ChangeSetRollingBack} {
		// Synthetic DB-only fixture: no network change has actually been applied.
		id := string(state)
		if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{ID: id, State: state, Plan: json.RawMessage(`{}`), Config: json.RawMessage(`{}`), CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		lab.dpkg(false, "--install", lab.packagePath("0.5.0~test2"))
		lab.dpkg(false, "--remove", "routeforge")
		if err := db.Exec("UPDATE changesets SET state='rolled_back' WHERE id=?", id).Error; err != nil {
			t.Fatal(err)
		}
	}
	configuration := lab.path("etc/default/routeforge")
	if got := lab.command(lab.binary(), "-version"); !strings.Contains(got, "0.5.0~test1") {
		t.Fatal("rejected upgrade replaced the installed binary")
	}
	if err := os.WriteFile(configuration, []byte("# administrator customization\nROUTEFORGE_OPTIONS=\"-listen 127.0.0.1:9080\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	lab.dpkg(true, "--install", lab.packagePath("0.5.0~test2"))
	if got := lab.command(lab.binary(), "-version"); !strings.Contains(got, "0.5.0~test2") {
		t.Fatal(got)
	}
	legacyAfter, err := os.ReadFile(lab.path("etc/routeforge/admin.token"))
	if err != nil || string(legacyAfter) != legacyToken {
		t.Fatal("upgrade changed the inert legacy bootstrap token")
	}
	content, err := os.ReadFile(configuration)
	if err != nil || !strings.Contains(string(content), "administrator customization") {
		t.Fatal("upgrade lost local conffile")
	}
	lab.assertBackups(77)
	lab.dpkg(false, "--install", lab.packagePath("0.5.0~test1"))
	if got := lab.command(lab.binary(), "-version"); !strings.Contains(got, "0.5.0~test2") {
		t.Fatal("rejected downgrade replaced the installed binary")
	}
	lab.requireExists("etc/systemd/system/multi-user.target.wants/routeforge.service")
	lab.dpkg(true, "--remove", "routeforge")
	lab.requireAbsent("etc/systemd/system/multi-user.target.wants/routeforge.service")
	lab.requireExists("etc/default/routeforge", "etc/routeforge/admin.token", "var/lib/routeforge/routeforge.db")
	lab.requireAbsent("usr/bin/routeforged")
	lab.dpkg(true, "--purge", "routeforge")
	lab.requireAbsent("etc/default/routeforge", "etc/routeforge/admin.token")
	lab.requireExists("var/lib/routeforge/routeforge.db", "var/lib/routeforge/backups")
	lab.dpkg(true, "--install", lab.packagePath("0.5.0~test2"))
	lab.requireAbsent("etc/routeforge/admin.token")
	var generation int
	if err := db.Raw("SELECT generation FROM config_state").Scan(&generation).Error; err != nil || generation != 77 {
		t.Fatalf("retained generation=%d err=%v", generation, err)
	}
}

func (l *packageLab) assertBackups(generation int) {
	l.t.Helper()
	paths, err := filepath.Glob(l.path("var/lib/routeforge/backups/before-upgrade-*.db"))
	if err != nil || len(paths) == 0 {
		l.t.Fatal("no upgrade backups")
	}
	for _, path := range paths {
		if output := l.command(l.binary(), "maintenance", "verify", "-backup", path); !strings.Contains(output, "Verified SQLite-only backup") {
			l.t.Fatal(output)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			l.t.Fatal("insecure backup")
		}
		db, err := store.OpenSQLite(path)
		if err != nil {
			l.t.Fatal(err)
		}
		var actual int
		err = db.Raw("SELECT generation FROM config_state").Scan(&actual).Error
		sqlDB, _ := db.DB()
		sqlDB.Close()
		if err != nil || actual != generation {
			l.t.Fatalf("backup generation=%d err=%v", actual, err)
		}
	}
}
