//go:build linux

package processlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLockExcludesDaemonAndMaintenanceAcrossAliases(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "state.db")
	lock, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if other, err := Acquire(filepath.Join(alias, "state.db")); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("want busy, got %v", err)
	}
	lock.Close()
	other, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
}

func TestLockRejectsURIsAndSymlinkLockFiles(t *testing.T) {
	for _, path := range []string{"", "file:/tmp/state.db", "state.db?mode=ro"} {
		if file, err := Acquire(path); err == nil {
			file.Close()
			t.Fatalf("accepted %q", path)
		}
	}
	root := t.TempDir()
	path := filepath.Join(root, "state.db")
	if err := os.Symlink(filepath.Join(root, "other"), path+".lock"); err != nil {
		t.Fatal(err)
	}
	if file, err := Acquire(path); err == nil {
		file.Close()
		t.Fatal("accepted symlink lock")
	}
}
