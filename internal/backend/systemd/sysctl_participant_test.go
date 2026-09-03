package systemd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"routeforge/internal/backend/filetxn"
)

type sysctlRunner struct {
	outputs []string
	calls   [][]string
}

func (r *sysctlRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	if len(r.outputs) == 0 {
		return nil, nil
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return []byte(output), nil
}

func TestSysctlParticipantRestoresFileAndLiveValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "90-routeforge.conf")
	if err := os.WriteFile(path, []byte("net.ipv4.ip_forward=0\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	runner := &sysctlRunner{outputs: []string{"0"}}
	participant := NewSysctlParticipant(runner, path, true)
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("net.ipv4.ip_forward=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := participant.Restore(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "net.ipv4.ip_forward=0\n" {
		t.Fatalf("restored content = %q", content)
	}
	if len(runner.calls) != 3 || runner.calls[2][2] != "net.ipv4.ip_forward=0" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestSysctlParticipantHealthChecksLiveValue(t *testing.T) {
	runner := &sysctlRunner{outputs: []string{"1\n"}}
	participant := NewSysctlParticipant(runner, filepath.Join(t.TempDir(), "90-routeforge.conf"), true)
	if err := participant.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSysctlParticipantRejectsUnexpectedRestoreDirectiveBeforeMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "90-routeforge.conf")
	raw, err := json.Marshal(sysctlSnapshot{
		File:      filetxn.Snapshot{Exists: true, Content: []byte("kernel.hostname=compromised\n"), Mode: 0o644},
		LiveValue: "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := &sysctlRunner{}
	participant := NewSysctlParticipant(runner, path, true)
	if err := participant.Restore(context.Background(), raw); err == nil {
		t.Fatal("expected unexpected sysctl directive to be rejected")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("restore ran sysctl before validation: %#v", runner.calls)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("restore wrote drop-in before validation: %v", err)
	}
}
