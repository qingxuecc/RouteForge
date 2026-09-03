package networkmanager

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"routeforge/internal/backend/filetxn"
)

type scriptedResult struct {
	output string
	err    error
}

type scriptedRunner struct {
	results []scriptedResult
	calls   []call
}

func (r *scriptedRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, call{name: name, args: args})
	if len(r.results) == 0 {
		return nil, nil
	}
	result := r.results[0]
	r.results = r.results[1:]
	return []byte(result.output), result.err
}

func TestParticipantSnapshotsAndRestoresOwnedKeyfiles(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "routeforge-wan.nmconnection")
	if err := os.WriteFile(path, []byte("[connection]\nid=routeforge:wan:old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:wan:old\nexternal"},
		{output: "routeforge:wan:old"},
		{output: path},
		{output: "routeforge:wan:new"},
		{},
		{},
		{},
	}}
	participant := NewParticipant(runner, directory, nil)
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := participant.Restore(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "[connection]\nid=routeforge:wan:old\n" {
		t.Fatalf("restored content = %q", content)
	}
	if len(runner.calls) != 7 || runner.calls[4].args[1] != "delete" || runner.calls[6].args[1] != "up" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestParticipantHealthRequiresEveryDesiredConnection(t *testing.T) {
	runner := &scriptedRunner{results: []scriptedResult{{output: "routeforge:bridge:br-lan"}}}
	participant := NewParticipant(runner, t.TempDir(), []Profile{
		{ID: "routeforge:bridge:br-lan"},
		{ID: "routeforge:wan:one"},
	})
	if err := participant.Health(context.Background()); err == nil {
		t.Fatal("expected missing active WAN to fail health check")
	}
}

func TestParticipantHealthChecksLANAddressAndWANDefaultRoute(t *testing.T) {
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:bridge:br-lan\nrouteforge:wan:one"},
		{output: `[{"ifname":"br-lan","addr_info":[{"family":"inet","local":"10.10.1.1","prefixlen":24}]}]`},
		{output: `[{"dst":"default","gateway":"192.0.2.1","dev":"wan0"}]`},
	}}
	participant := NewParticipantWithHealth(runner, t.TempDir(), []Profile{
		{ID: "routeforge:bridge:br-lan"},
		{ID: "routeforge:wan:one"},
	}, HealthConfig{
		LANBridge:           "br-lan",
		LANCIDR:             "10.10.1.1/24",
		WANIfName:           "wan0",
		WANGateway:          "192.0.2.1",
		RequireDefaultRoute: true,
	})
	if err := participant.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 3 || runner.calls[1].name != "ip" || runner.calls[2].args[1] != "route" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestParticipantHealthRejectsMissingLANAddress(t *testing.T) {
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:bridge:br-lan"},
		{output: `[{"ifname":"br-lan","addr_info":[]}]`},
	}}
	participant := NewParticipantWithHealth(runner, t.TempDir(), []Profile{{ID: "routeforge:bridge:br-lan"}}, HealthConfig{
		LANBridge: "br-lan",
		LANCIDR:   "10.10.1.1/24",
	})
	if err := participant.Health(context.Background()); err == nil {
		t.Fatal("expected missing LAN address to fail health check")
	}
}

func TestParticipantHealthRejectsChangedInterfaceIdentity(t *testing.T) {
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:wan:one"},
		{output: `[{"ifname":"wan0","address":"02:00:00:00:00:99"}]`},
	}}
	participant := NewParticipantWithHealth(runner, t.TempDir(), []Profile{{ID: "routeforge:wan:one"}}, HealthConfig{
		InterfaceMACs: map[string]string{"wan0": "02:00:00:00:00:01"},
	})
	if err := participant.Health(context.Background()); err == nil {
		t.Fatal("expected changed interface identity to fail health check")
	}
}

func TestParticipantRejectsKeyfileOutsideManagedDirectory(t *testing.T) {
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:wan:one"},
		{},
		{output: filepath.Join(t.TempDir(), "outside.nmconnection")},
	}}
	participant := NewParticipant(runner, t.TempDir(), nil)
	if _, err := participant.Snapshot(context.Background()); err == nil {
		t.Fatal("expected unsafe keyfile path to be rejected")
	}
}

func TestParticipantValidatesEntireRestoreSnapshotBeforeMutation(t *testing.T) {
	directory := t.TempDir()
	snapshot, err := json.Marshal(participantSnapshot{Profiles: []profileSnapshot{
		{
			ID:   "routeforge:wan:one",
			Path: filepath.Join(directory, "one.nmconnection"),
			File: filetxn.Snapshot{Exists: true, Content: []byte("safe"), Mode: 0o600},
		},
		{
			ID:   "routeforge:wan:two",
			Path: filepath.Join(t.TempDir(), "outside.nmconnection"),
			File: filetxn.Snapshot{Exists: true, Content: []byte("unsafe"), Mode: 0o600},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	runner := &scriptedRunner{}
	participant := NewParticipant(runner, directory, nil)
	if err := participant.Restore(context.Background(), snapshot); err == nil {
		t.Fatal("expected unsafe restore snapshot to be rejected")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("restore mutated NetworkManager before validation: %#v", runner.calls)
	}
}
