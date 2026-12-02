package networkmanager

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

type filenameListRunner struct {
	keyfile string
	calls   []call
}

func (r *filenameListRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, call{name: name, args: args})
	fields := ""
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "-f" || args[index] == "-g" {
			fields = args[index+1]
			break
		}
	}
	switch fields {
	case "NAME,FILENAME":
		escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace
		return []byte(escape("routeforge:wan:old") + ":" + escape(r.keyfile)), nil
	case "NAME":
		return []byte("routeforge:wan:old"), nil
	case "GENERAL.FILENAME":
		return nil, errors.New(`exit status 2: invalid field "GENERAL.FILENAME"`)
	default:
		return nil, nil
	}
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
		{output: strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace("routeforge:wan:old") + ":" + strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace(path) + "\nexternal:/tmp/external.nmconnection"},
		{output: "routeforge:wan:old"},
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
	if len(runner.calls) != 6 || runner.calls[3].args[1] != "delete" || runner.calls[5].args[1] != "up" {
		t.Fatalf("calls = %#v", runner.calls)
	}
}

func TestParticipantSnapshotsExistingProfileWithoutGeneralFilename(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "routeforge:wan:old.nmconnection")
	if err := os.WriteFile(path, []byte("[connection]\nid=routeforge:wan:old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &filenameListRunner{keyfile: path}
	participant := NewParticipant(runner, directory, nil)
	if _, err := participant.Snapshot(context.Background()); err != nil {
		t.Fatalf("snapshot existing profile: %v", err)
	}
	for _, call := range runner.calls {
		if strings.Contains(strings.Join(call.args, " "), "GENERAL.FILENAME") {
			t.Fatalf("snapshot used unsupported GENERAL.FILENAME query: %#v", call.args)
		}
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
		{output: `[{"dst":"default","gateway":"192.0.2.1"}]`},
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
	outside := filepath.Join(t.TempDir(), "outside.nmconnection")
	runner := &scriptedRunner{results: []scriptedResult{
		{output: strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace("routeforge:wan:one") + ":" + outside},
		{},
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

func TestParticipantSnapshotsAndDeletesAdoptedProfiles(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "external.nmconnection")
	if err := os.WriteFile(path, []byte("[connection]\nid=External LAN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace
	runner := &scriptedRunner{results: []scriptedResult{
		{output: escape("External LAN") + ":" + escape(path)},
		{output: "External LAN"},
		{output: "External LAN"},
		{},
		{},
	}}
	participant := NewParticipantWithHealthAndTakeovers(runner, directory, nil, []string{"External LAN"}, HealthConfig{})
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var decoded participantSnapshot
	if err := json.Unmarshal(snapshot, &decoded); err != nil || len(decoded.Profiles) != 1 || decoded.Profiles[0].ID != "External LAN" {
		t.Fatalf("snapshot = %s, error = %v", snapshot, err)
	}
	foundDelete := false
	for _, call := range runner.calls {
		if len(call.args) == 4 && call.args[0] == "connection" && call.args[1] == "delete" && call.args[3] == "External LAN" {
			foundDelete = true
		}
	}
	if !foundDelete {
		t.Fatalf("adopted profile was not deleted: %#v", runner.calls)
	}
}

func TestParticipantAcceptsConsumedTakeoverWhenReplacementExists(t *testing.T) {
	directory := t.TempDir()
	replacementPath := filepath.Join(directory, "routeforge-bridge.nmconnection")
	if err := os.WriteFile(replacementPath, []byte("[connection]\nid=routeforge:bridge:br-lan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace
	runner := &scriptedRunner{results: []scriptedResult{
		{output: escape("routeforge:bridge:br-lan") + ":" + escape(replacementPath)},
		{output: "routeforge:bridge:br-lan"},
	}}
	participant := NewParticipantWithHealthAndTakeoverMappings(runner, directory, nil, []ConnectionTakeover{{ID: "External LAN", ReplacementID: "routeforge:bridge:br-lan"}}, HealthConfig{})
	if _, err := participant.Snapshot(context.Background()); err != nil {
		t.Fatalf("snapshot after completed takeover: %v", err)
	}
}

func TestParticipantRollbackRestoresAndReactivatesAdoptedProfile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "external.nmconnection")
	raw, err := json.Marshal(participantSnapshot{Profiles: []profileSnapshot{{
		ID: "External LAN", Path: path, Active: true,
		File: filetxn.Snapshot{Exists: true, Content: []byte("[connection]\nid=External LAN\n"), Mode: 0o600},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	runner := &scriptedRunner{results: []scriptedResult{
		{output: "routeforge:bridge:br-lan"}, {}, {}, {},
	}}
	participant := NewParticipantWithHealthAndTakeovers(runner, directory, nil, []string{"External LAN"}, HealthConfig{})
	if err := participant.Restore(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "[connection]\nid=External LAN\n" {
		t.Fatalf("restored content=%q error=%v", content, err)
	}
	last := runner.calls[len(runner.calls)-1]
	if len(last.args) != 4 || last.args[0] != "connection" || last.args[1] != "up" || last.args[3] != "External LAN" {
		t.Fatalf("last call = %#v", last)
	}
}
