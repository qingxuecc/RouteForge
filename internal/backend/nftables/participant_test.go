package nftables

import (
	"context"
	"os"
	"strings"
	"testing"
)

const tableList = `{"nftables":[{"metainfo":{"version":"1"}},{"table":{"family":"inet","name":"routeforge_filter"}},{"table":{"family":"ip","name":"routeforge_nat"}},{"table":{"family":"inet","name":"routeforge_policy"}},{"table":{"family":"ip","name":"docker"}}]}`

type participantRunner struct {
	loadedScripts []string
}

func (r *participantRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	joined := strings.Join(args, " ")
	switch joined {
	case "-j list tables":
		return []byte(tableList), nil
	case "list table inet routeforge_filter":
		return []byte("table inet routeforge_filter { }\n"), nil
	case "list table ip routeforge_nat":
		return []byte("table ip routeforge_nat { }\n"), nil
	case "list table inet routeforge_policy":
		return []byte("table inet routeforge_policy { }\n"), nil
	}
	if len(args) >= 2 && args[len(args)-2] == "-f" {
		content, err := os.ReadFile(args[len(args)-1])
		if err != nil {
			return nil, err
		}
		r.loadedScripts = append(r.loadedScripts, string(content))
	}
	return nil, nil
}

func TestParticipantSnapshotsHealthChecksAndRestoresOwnedTables(t *testing.T) {
	runner := &participantRunner{}
	participant := NewParticipant(runner, t.TempDir(), "table inet routeforge_filter {}\ntable ip routeforge_nat {}\ntable inet routeforge_policy {}\n")
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := participant.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := participant.Restore(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	if len(runner.loadedScripts) != 2 {
		t.Fatalf("loaded scripts = %d, want validation and apply", len(runner.loadedScripts))
	}
	loaded := runner.loadedScripts[len(runner.loadedScripts)-1]
	if !strings.Contains(loaded, "delete table inet routeforge_filter") || !strings.Contains(loaded, "table ip routeforge_nat { }") {
		t.Fatalf("restore script = %q", loaded)
	}
}

func TestParticipantRejectsUnownedSnapshotTable(t *testing.T) {
	participant := NewParticipant(&participantRunner{}, t.TempDir(), "")
	err := participant.Restore(context.Background(), []byte(`{"tables":[{"family":"ip","name":"docker","rules":"table ip docker {}"}]}`))
	if err == nil {
		t.Fatal("expected unowned table to be rejected")
	}
}

func TestParticipantRejectsCommandsOutsideOwnedSnapshotTable(t *testing.T) {
	runner := &participantRunner{}
	participant := NewParticipant(runner, t.TempDir(), "")
	err := participant.Restore(context.Background(), []byte(`{"tables":[{"family":"inet","name":"routeforge_filter","rules":"table inet routeforge_filter {}\ndelete table ip docker"}]}`))
	if err == nil {
		t.Fatal("expected injected nftables command to be rejected")
	}
	if len(runner.loadedScripts) != 0 {
		t.Fatal("restore invoked nft before validating the complete snapshot")
	}
}

func TestParticipantRejectsIncludeInOwnedSnapshotTable(t *testing.T) {
	runner := &participantRunner{}
	participant := NewParticipant(runner, t.TempDir(), "")
	err := participant.Restore(context.Background(), []byte(`{"tables":[{"family":"inet","name":"routeforge_filter","rules":"table inet routeforge_filter { include \"/tmp/foreign.nft\" }"}]}`))
	if err == nil {
		t.Fatal("expected nftables include to be rejected")
	}
	if len(runner.loadedScripts) != 0 {
		t.Fatal("restore invoked nft before validating the complete snapshot")
	}
}
