package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAdminTokenRequiresPrivateRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.token")
	if err := os.WriteFile(path, []byte("bootstrap-token-with-at-least-32-characters\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	token, err := readAdminToken(path)
	if err != nil || token != "bootstrap-token-with-at-least-32-characters" {
		t.Fatalf("token = %q, error = %v", token, err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readAdminToken(path); err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("permission error = %v", err)
	}
}

func TestIsLocalListenAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		if !isLocalListenAddress(address) {
			t.Fatalf("%q should be local", address)
		}
	}
	if isLocalListenAddress("0.0.0.0:8080") {
		t.Fatal("wildcard address should not be local")
	}
}
