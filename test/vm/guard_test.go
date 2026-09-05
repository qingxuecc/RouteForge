//go:build linux

package vm_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Negative guards only: the ordinary suite must never exercise guest mutations.
func TestLifecycleRefusesInvalidInvocation(t *testing.T) {
	for _, args := range [][]string{nil, {"invalid", "missing-old", "missing-new"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		output, err := exec.CommandContext(ctx, "bash", append([]string{"lifecycle.sh"}, args...)...).CombinedOutput()
		cancel()
		if err == nil || (!strings.Contains(string(output), "Usage:") && !strings.Contains(string(output), "Invalid phase")) {
			t.Fatalf("invalid invocation did not fail safely: %v %s", err, output)
		}
	}
}

func TestLifecycleRefusesUnprivilegedHost(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("never run the mutating entry point as root in the ordinary suite")
	}
	directory := t.TempDir()
	oldPackage, newPackage := filepath.Join(directory, "old.deb"), filepath.Join(directory, "new.deb")
	for _, path := range []string{oldPackage, newPackage} {
		if err := os.WriteFile(path, []byte("deliberately not a Debian archive"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "bash", "lifecycle.sh", "prepare", oldPackage, newPackage).CombinedOutput()
	if err == nil || !strings.Contains(string(output), "require root inside a disposable VM") {
		t.Fatalf("host invocation did not fail at root guard: %v %s", err, output)
	}
}

func TestShellSyntax(t *testing.T) {
	for _, path := range []string{"lifecycle.sh", "common.sh", "../../scripts/preflight-deb.sh"} {
		if output, err := exec.Command("bash", "-n", path).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", path, err, output)
		}
	}
}
