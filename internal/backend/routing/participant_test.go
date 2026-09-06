package routing

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type fakeRunner struct {
	outputs [][]byte
	calls   [][]string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	if len(r.outputs) == 0 {
		return []byte("[]"), nil
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return output, nil
}

func TestApplyUsesTheUplinkGatewayForEthernetPolicyTable(t *testing.T) {
	runner := &fakeRunner{outputs: [][]byte{[]byte(`[{"gateway":"192.0.2.1","dev":"eth0"}]`)}}
	participant := NewParticipant(runner, []Slot{{UplinkID: "wan", IfName: "eth0", Mark: 0x10001, Table: 10001, Priority: 11001}})
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, call := range runner.calls {
		joined += strings.Join(call, " ") + "\n"
	}
	if !strings.Contains(joined, "ip route add default via 192.0.2.1 dev eth0 table 10001 protocol 186") {
		t.Fatalf("calls:\n%s", joined)
	}
}

func TestBuildSlotsIsStableAndSnapshotRejectsPriorityCollision(t *testing.T) {
	uplinks := []domain.Uplink{{ID: "second", InterfaceID: "b", Type: domain.UplinkEthernet, Enabled: true}, {ID: "first", InterfaceID: "a", Type: domain.UplinkEthernet, Enabled: true}}
	slots := BuildSlots(uplinks, map[string]string{"a": "eth0", "b": "eth1"})
	if len(slots) != 2 || slots[0].UplinkID != "first" || slots[0].Table != 10000+domain.UplinkRoutingSlot("first") {
		t.Fatalf("slots=%#v", slots)
	}
	runner := &fakeRunner{outputs: [][]byte{[]byte(fmt.Sprintf(`[{"priority":%d,"table":254,"fwmark":"0x1","protocol":4}]`, slots[0].Priority))}}
	participant := NewParticipant(runner, slots[:1])
	if _, err := participant.Snapshot(context.Background()); err == nil || !strings.Contains(err.Error(), "external rule") {
		t.Fatalf("collision error=%v", err)
	}
}
