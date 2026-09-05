package maintenance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitializeTokenIsPrivateAndIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.token")
	if err := InitializeToken(path); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil || len(first) != 65 {
		t.Fatalf("token generation: %v", err)
	}
	if err := InitializeToken(path); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("token changed")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("insecure token")
	}
	alias := filepath.Join(filepath.Dir(path), "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	if err := InitializeToken(alias); err == nil {
		t.Fatal("symlink accepted")
	}
	os.Chmod(path, 0644)
	if err := InitializeToken(path); err == nil {
		t.Fatal("public token accepted")
	}
}
