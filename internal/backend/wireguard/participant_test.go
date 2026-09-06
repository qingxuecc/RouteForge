package wireguard

import (
	"bytes"
	"context"
	"os"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

type testRunner struct {
	outputs [][]byte
	configs [][]byte
}

func (r *testRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "wg" && len(args) == 3 && args[0] == "setconf" {
		config, err := os.ReadFile(args[2])
		if err != nil {
			return nil, err
		}
		r.configs = append(r.configs, config)
	}
	if len(r.outputs) == 0 {
		return nil, nil
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return output, nil
}

func TestParticipantEncryptsSnapshotAndAppliesConfigThroughPrivateFile(t *testing.T) {
	secretStore, _ := security.NewSecretStore(bytes.Repeat([]byte{8}, 32))
	previous := []byte("[Interface]\nPrivateKey = previous-secret\n")
	runner := &testRunner{outputs: [][]byte{previous}}
	desired := DesiredTunnel{
		Tunnel:  domain.WireGuardTunnel{ID: "remote", InterfaceName: "wg-rf0", ListenPort: 51820, Peers: []domain.WireGuardPeer{{ID: "laptop", PublicKey: "peer", AllowedIPs: []string{"10.99.0.2/32"}}}},
		Secrets: domain.WireGuardSecrets{PrivateKey: "new-secret", PresharedKeys: map[string]string{"laptop": "psk-secret"}},
	}
	participant := NewParticipant(runner, secretStore, t.TempDir(), []DesiredTunnel{desired})
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(snapshot, []byte("previous-secret")) {
		t.Fatalf("snapshot disclosed private key: %s", snapshot)
	}
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.configs) != 1 || !bytes.Contains(runner.configs[0], []byte("PrivateKey = new-secret")) || !bytes.Contains(runner.configs[0], []byte("PresharedKey = psk-secret")) {
		t.Fatalf("applied configs=%q", runner.configs)
	}
	if err := participant.Restore(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	if len(runner.configs) != 2 || !bytes.Equal(runner.configs[1], previous) {
		t.Fatalf("restored configs=%q", runner.configs)
	}
}
