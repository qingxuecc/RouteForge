package networkmanager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"routeforge/internal/domain"
)

type bridgeDiscovererStub struct{ items []domain.ObservedInterface }

func (d bridgeDiscovererStub) Interfaces(context.Context) ([]domain.ObservedInterface, error) {
	return d.items, nil
}

func TestBridgeInspectorCombinesSysfsPortsAndNetworkManager(t *testing.T) {
	sysfs := t.TempDir()
	for _, path := range []string{"br-lan/bridge", "br-lan/brif/enp1s0"} {
		if err := os.MkdirAll(filepath.Join(sysfs, path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runner := &scriptedRunner{results: []scriptedResult{{output: "LAN:bridge-uuid:bridge:br-lan:/etc/NetworkManager/system-connections/LAN.nmconnection\nLAN port:port-uuid:ethernet:enp1s0:/etc/NetworkManager/system-connections/LAN-port.nmconnection"}}}
	inspector := NewBridgeInspector(runner, bridgeDiscovererStub{items: []domain.ObservedInterface{
		{IfName: "br-lan", MAC: "02:00:00:00:00:01", MTU: 1500, Addresses: []string{"10.10.1.1/24"}},
		{IfName: "enp1s0", MAC: "02:00:00:00:00:02", MTU: 1500},
	}}, sysfs)
	bridges, err := inspector.Bridges(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(bridges) != 1 || bridges[0].IfName != "br-lan" || len(bridges[0].Ports) != 1 || bridges[0].Ports[0].MAC != "02:00:00:00:00:02" {
		t.Fatalf("bridges = %#v", bridges)
	}
	if len(bridges[0].Connections) != 2 || bridges[0].Connections[0].ID != "LAN" {
		t.Fatalf("connections = %#v", bridges[0].Connections)
	}
}
