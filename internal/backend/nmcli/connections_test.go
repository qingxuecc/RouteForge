package nmcli

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type runnerStub struct {
	output string
	err    error
	args   []string
}

func (r *runnerStub) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	r.args = append([]string(nil), args...)
	return []byte(r.output), r.err
}

func TestListConnectionFilesParsesEscapedNamesAndPaths(t *testing.T) {
	runner := &runnerStub{output: `routeforge\:wan\:one:/etc/NetworkManager/system-connections/routeforge\:wan\\one.nmconnection`}
	got, err := ListConnectionFiles(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	want := []ConnectionFile{{ID: "routeforge:wan:one", Path: `/etc/NetworkManager/system-connections/routeforge:wan\one.nmconnection`}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("connections = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(runner.args, []string{"-t", "--escape", "yes", "-f", "NAME,FILENAME", "connection", "show"}) {
		t.Fatalf("nmcli arguments = %#v", runner.args)
	}
}

func TestListConnectionFilesRejectsMalformedOutput(t *testing.T) {
	for _, output := range []string{"missing-filename", `routeforge\:wan\:one:/path\`} {
		runner := &runnerStub{output: output}
		if _, err := ListConnectionFiles(context.Background(), runner); err == nil {
			t.Fatalf("malformed output %q accepted", output)
		}
	}
	runner := &runnerStub{err: errors.New("nmcli unavailable")}
	if _, err := ListConnectionFiles(context.Background(), runner); err == nil {
		t.Fatal("nmcli error was discarded")
	}
}

func TestListConnectionsParsesStableMetadata(t *testing.T) {
	runner := &runnerStub{output: `Office\: LAN:4f847609-8d53-4c71-a778-e4d93fc9461a:bridge:br-lan:/etc/NetworkManager/system-connections/Office\: LAN.nmconnection`}
	got, err := ListConnections(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	want := []Connection{{
		ID: "Office: LAN", UUID: "4f847609-8d53-4c71-a778-e4d93fc9461a", Type: "bridge", Device: "br-lan",
		Path: "/etc/NetworkManager/system-connections/Office: LAN.nmconnection",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("connections = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(runner.args, []string{"-t", "--escape", "yes", "-f", "NAME,UUID,TYPE,DEVICE,FILENAME", "connection", "show"}) {
		t.Fatalf("nmcli arguments = %#v", runner.args)
	}
}
