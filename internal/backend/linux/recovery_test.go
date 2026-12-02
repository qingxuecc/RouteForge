package linux

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"routeforge/internal/backend/filetxn"
	"routeforge/internal/domain"
)

func TestBuildForRestoreDoesNotRequireDiscoveryOrDesiredConfig(t *testing.T) {
	factory := NewParticipantFactory(runnerStub{}, nil, Paths{})
	participants, err := factory.BuildForRestore(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"networkmanager", "sysctl", "nftables", "dnsmasq"}
	if len(participants) != len(want) {
		t.Fatalf("got %d participants", len(participants))
	}
	for i, participant := range participants {
		if participant.Name() != want[i] {
			t.Fatalf("participant %d = %s", i, participant.Name())
		}
	}
}

func TestBuildForConfigRestoreAuthorizesAdoptedNetworkManagerSnapshot(t *testing.T) {
	directory := t.TempDir()
	factory := NewParticipantFactory(runnerStub{}, nil, Paths{NetworkManagerConnections: directory})
	config := domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{
		ID: "lan", BridgeName: "br-lan", TakeoverConnectionIDs: []string{"External LAN"},
	}}}
	participants, err := factory.BuildForConfigRestore(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "external.nmconnection")
	snapshot, err := json.Marshal(map[string]any{"profiles": []any{map[string]any{
		"id": "External LAN", "path": path, "active": false,
		"file": filetxn.Snapshot{Exists: true, Content: []byte("[connection]\nid=External LAN\n"), Mode: 0o600},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := participants[0].Restore(context.Background(), snapshot); err != nil {
		t.Fatalf("restore adopted snapshot: %v", err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "[connection]\nid=External LAN\n" {
		t.Fatalf("restored content=%q error=%v", content, err)
	}
}
