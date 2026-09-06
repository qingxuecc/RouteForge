package qos

import (
	"context"
	"errors"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

type fakeRunner struct {
	outputs [][]byte
	errors  []error
	calls   [][]string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	var output []byte
	var err error
	if len(r.outputs) > 0 {
		output, r.outputs = r.outputs[0], r.outputs[1:]
	}
	if len(r.errors) > 0 {
		err, r.errors = r.errors[0], r.errors[1:]
	}
	return output, err
}

func TestSnapshotRejectsExternalRootQDisc(t *testing.T) {
	runner := &fakeRunner{outputs: [][]byte{[]byte(`[{"kind":"fq_codel","handle":"0:","root":true}]`)}}
	participant := NewParticipant(runner, []domain.QoSPolicy{{ID: "wan-qos", UplinkID: "wan", Enabled: true}}, []domain.Uplink{{ID: "wan", InterfaceID: "physical", Type: domain.UplinkEthernet, Enabled: true}}, map[string]string{"physical": "eth0"})
	if _, err := participant.Snapshot(context.Background()); err == nil {
		t.Fatal("external qdisc was accepted")
	}
}

func TestApplyInstallsDedicatedIFBAndCAKE(t *testing.T) {
	runner := &fakeRunner{errors: []error{errors.New("device not found")}}
	policy := domain.QoSPolicy{ID: "wan-qos", UplinkID: "wan", UploadKbit: 1000, DownloadKbit: 5000, Diffserv: domain.CAKEDiffserv4, RTTMillis: 50, Enabled: true}
	participant := NewParticipant(runner, []domain.QoSPolicy{policy}, []domain.Uplink{{ID: "wan", InterfaceID: "physical", Type: domain.UplinkEthernet, Enabled: true}}, map[string]string{"physical": "eth0"})
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	foundCake := false
	for _, call := range runner.calls {
		if len(call) > 8 && call[0] == "tc" && call[8] == "cake" {
			foundCake = true
		}
	}
	if !foundCake {
		t.Fatalf("calls=%#v", runner.calls)
	}
}

func TestRemovingLastPolicyOnlyCleansOwnedIFBPair(t *testing.T) {
	runner := &fakeRunner{outputs: [][]byte{
		[]byte(`[{"ifname":"rfi9d0e45b2c8","ifalias":"routeforge:qos:wan"}]`),
		[]byte(`[{"kind":"cake","handle":"1:","root":true},{"kind":"ingress","handle":"ffff:","parent":"ffff:fff1"}]`),
		[]byte(`qdisc cake 1: root bandwidth 1000Kbit diffserv4 rtt 50ms overhead 0 nat no-ack-filter`),
		[]byte(`[{"kind":"cake","handle":"1:","root":true}]`),
		[]byte(`qdisc cake 1: root bandwidth 5000Kbit diffserv4 rtt 50ms overhead 0 nat no-ack-filter`),
	}}
	participant := NewParticipant(runner, nil, []domain.Uplink{{ID: "wan", InterfaceID: "physical", Type: domain.UplinkEthernet, Enabled: true}}, map[string]string{"physical": "eth0"})
	if _, err := participant.Snapshot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := participant.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	joined := make([]string, len(runner.calls))
	for index, call := range runner.calls {
		joined[index] = strings.Join(call, " ")
	}
	all := strings.Join(joined, "\n")
	if !strings.Contains(all, "tc qdisc del dev eth0 root") || !strings.Contains(all, "ip link delete rfi") {
		t.Fatalf("owned QoS cleanup calls missing:\n%s", all)
	}
}
