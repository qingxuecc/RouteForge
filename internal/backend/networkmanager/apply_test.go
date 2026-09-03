package networkmanager

import (
	"context"
	"testing"

	"routeforge/internal/domain"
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

func TestDHCPWANExplicitlyClearsPreviousStaticProperties(t *testing.T) {
	profile := wan(domain.ManagedInterface{
		ID:   "wan",
		IPv4: domain.IPv4Config{Method: domain.IPv4DHCP},
		MTU:  1500,
	}, "wan0")
	for _, key := range []string{"ipv4.addresses", "ipv4.gateway", "ipv4.dns"} {
		value, exists := profile.Properties[key]
		if !exists || value != "" {
			t.Fatalf("DHCP property %s = %q, exists=%v; want explicit empty value", key, value, exists)
		}
	}
}

func TestApplierSetsPortTypeBeforeController(t *testing.T) {
	runner := &fakeRunner{}
	applier := NewApplier(runner)
	err := applier.Apply(context.Background(), []Profile{{
		ID:     "routeforge:port:lan",
		Type:   "ethernet",
		IfName: "lan0",
		Properties: map[string]string{
			"connection.controller": "br-lan",
			"connection.port-type":  "bridge",
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 4 {
		t.Fatalf("calls = %#v", runner.calls)
	}
	modify := runner.calls[2].args
	if modify[3] != "connection.port-type" || modify[5] != "connection.controller" {
		t.Fatalf("modify arguments = %#v", modify)
	}
}

func TestBridgePortDoesNotRenderIPSettings(t *testing.T) {
	profile := bridgePort("lan", "lan0", "br-lan")
	for key := range profile.Properties {
		if key == "ipv4.method" || key == "ipv6.method" {
			t.Fatalf("bridge port contains invalid IP setting %s", key)
		}
	}
}
