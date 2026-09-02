package networkmanager

import (
	"context"
	"testing"
)

type call struct {
	name string
	args []string
}
type fakeRunner struct{ calls []call }

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, call{name, args})
	if len(args) > 0 && args[0] == "-t" {
		return []byte("other-profile\n"), nil
	}
	return nil, nil
}

func TestApplierUsesMachineReadableConnectionDiscovery(t *testing.T) {
	runner := &fakeRunner{}
	applier := NewApplier(runner)
	err := applier.Apply(context.Background(), []Profile{{ID: "routeforge:wan:a", Type: "ethernet", IfName: "wan0", Properties: map[string]string{"ipv4.method": "auto"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 4 {
		t.Fatalf("calls = %d, want 4", len(runner.calls))
	}
	if runner.calls[0].args[0] != "-t" {
		t.Fatalf("first command = %#v, want nmcli -t", runner.calls[0])
	}
	if runner.calls[1].args[1] != "add" {
		t.Fatalf("second command = %#v, want connection add", runner.calls[1])
	}
}
