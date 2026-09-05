//go:build linux && m51packaging

package packaging_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type packageLab struct {
	t              *testing.T
	root, packages string
}

func newPackageLab(t *testing.T, packages string) *packageLab {
	return &packageLab{t: t, root: t.TempDir(), packages: packages}
}
func (l *packageLab) path(relative string) string { return filepath.Join(l.root, relative) }
func (l *packageLab) binary() string              { return l.path("usr/bin/routeforged") }
func (l *packageLab) database() string            { return l.path("var/lib/routeforge/routeforge.db") }
func (l *packageLab) packagePath(version string) string {
	return filepath.Join(l.packages, "routeforge_"+version+"_"+os.Getenv("ROUTEFORGE_M51_ARCH")+".deb")
}

func (l *packageLab) dpkg(success bool, args ...string) {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	options := []string{"--root=" + l.root, "--log=" + l.path("dpkg.log"), "--force-not-root", "--force-script-chrootless", "--force-depends", "--force-confold"}
	output, err := exec.CommandContext(ctx, "dpkg", append(options, args...)...).CombinedOutput()
	if (err == nil) != success {
		l.t.Fatalf("dpkg %v success=%t err=%v\n%s", args, success, err, output)
	}
	if !success && !strings.Contains(string(output), "database is in use") && !strings.Contains(string(output), "active or failed ChangeSets") && !strings.Contains(string(output), "package downgrade is not supported") {
		l.t.Fatalf("dpkg failed for unexpected reason:\n%s", output)
	}
}

func (l *packageLab) command(name string, args ...string) string {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		l.t.Fatalf("%s %v: %v\n%s", name, args, err, output)
	}
	return string(output)
}

func (l *packageLab) token() string {
	l.t.Helper()
	content, err := os.ReadFile(l.path("etc/routeforge/admin.token"))
	if err != nil {
		l.t.Fatal(err)
	}
	return string(content)
}

func (l *packageLab) requireExists(paths ...string) {
	l.t.Helper()
	for _, path := range paths {
		// systemctl --root creates absolute links whose targets belong to that
		// root, not the host filesystem used by this non-chroot test process.
		if _, err := os.Lstat(l.path(path)); err != nil {
			l.t.Fatal(path, err)
		}
	}
}
func (l *packageLab) requireAbsent(paths ...string) {
	l.t.Helper()
	for _, path := range paths {
		if _, err := os.Lstat(l.path(path)); !os.IsNotExist(err) {
			l.t.Fatalf("%s still exists", path)
		}
	}
}

func (l *packageLab) validateUnit() {
	l.t.Helper()
	// Minimal target root makes verify independent of the host's installed unit.
	directory := l.path("usr/lib/systemd/system")
	for _, name := range []string{"sysinit.target", "basic.target", "shutdown.target"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("[Unit]\nDescription=Test fixture\nDefaultDependencies=no\n"), 0644); err != nil {
			l.t.Fatal(err)
		}
	}
	l.command("systemd-analyze", "verify", "--root="+l.root, "routeforge.service")
}
