//go:build linux && m51packaging

package packaging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"routeforge/internal/preflight"
)

func TestPackagedPreflightReadOnly(t *testing.T) {
	packages := os.Getenv("ROUTEFORGE_M51_PACKAGES")
	if packages == "" {
		t.Skip("run scripts/test-m51-packaging.sh")
	}
	if os.Geteuid() == 0 {
		t.Fatal("packaging tests must not run as root")
	}
	lab := newPackageLab(t, packages)
	lab.dpkg(true, "--install", lab.packagePath("0.5.0~test2"))
	token := lab.token()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, lab.binary(), "preflight", "-json")
	// stdout is a report even if host permissions/readiness cause exit 1.
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var report preflight.Report
	if decodeErr := json.Unmarshal(stdout.Bytes(), &report); decodeErr != nil || len(report.Checks) == 0 {
		t.Fatalf("invalid report: %v stdout=%s stderr=%s", decodeErr, stdout.String(), stderr.String())
	}
	if (err != nil) != report.Blocked {
		t.Fatal("exit code does not match report", err, stderr.String())
	}
	lab.requireAbsent("var/lib/routeforge/routeforge.db", "var/lib/routeforge/routeforge.db.lock", "etc/systemd/system/multi-user.target.wants/routeforge.service")
	if lab.token() != token {
		t.Fatal("preflight changed credentials")
	}
	lab.requireExists("usr/share/doc/routeforge/COMPATIBILITY.md", "usr/share/doc/routeforge/VM_VALIDATION.md")
}
