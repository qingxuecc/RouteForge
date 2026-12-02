package pppoe

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

type fakeCall struct {
	name string
	args []string
}

type fakeRunner struct {
	outputs [][]byte
	calls   []fakeCall
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, fakeCall{name: name, args: append([]string(nil), args...)})
	if len(r.outputs) == 0 {
		return nil, nil
	}
	result := r.outputs[0]
	r.outputs = r.outputs[1:]
	return result, nil
}

func TestSnapshotEncryptsExistingPPPoEKeyfile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "old.nmconnection")
	if err := os.WriteFile(path, []byte("password=previous-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`).Replace
	runner := &fakeRunner{outputs: [][]byte{[]byte(escape("routeforge:pppoe:wan") + ":" + escape(path)), []byte("routeforge:pppoe:wan\n")}}
	store, _ := security.NewSecretStore(bytes.Repeat([]byte{2}, 32))
	participant := NewParticipant(runner, store, directory, []DesiredUplink{{Uplink: domain.Uplink{ID: "wan", Type: domain.UplinkPPPoE}}})
	snapshot, err := participant.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(snapshot, []byte("previous-secret")) {
		t.Fatalf("snapshot leaked password: %s", snapshot)
	}
	for _, call := range runner.calls {
		if strings.Contains(strings.Join(call.args, " "), "GENERAL.FILENAME") {
			t.Fatalf("snapshot used unsupported GENERAL.FILENAME query: %#v", call.args)
		}
	}
}

func TestRenderKeyfileUsesStableInterfaceAndDoesNotUseShell(t *testing.T) {
	files := renderKeyfiles(DesiredUplink{Uplink: domain.Uplink{ID: "wan", Type: domain.UplinkPPPoE, Username: "user", ServiceName: "isp", MTU: 1492, MRU: 1492}, Password: "secret", ParentIfName: "eth0"})
	if len(files) != 1 || !bytes.Contains(files[0].content, []byte("type=pppoe")) || !bytes.Contains(files[0].content, []byte("password=secret")) || !bytes.Contains(files[0].content, []byte("interface-name=rfw")) {
		t.Fatalf("keyfiles=%q", files)
	}
}
