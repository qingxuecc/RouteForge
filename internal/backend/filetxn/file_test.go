package filetxn

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureAndRestoreFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "managed.conf")
	if err := os.WriteFile(path, []byte("before\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	snapshot, err := Capture(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(path, snapshot); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "before\n" || info.Mode().Perm() != 0o640 {
		t.Fatalf("content = %q, mode = %o", content, info.Mode().Perm())
	}
}

func TestRestoreRemovesFileThatDidNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "managed.conf")
	snapshot, err := Capture(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("created"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(path, snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stat error = %v, want not exist", err)
	}
}

func TestCaptureRejectsSymbolicLink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target")
	link := filepath.Join(directory, "managed.conf")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Capture(link); err == nil {
		t.Fatal("expected symbolic link to be rejected")
	}
}
