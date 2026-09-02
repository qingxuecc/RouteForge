package transaction

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

type testParticipant struct {
	name     string
	events   *[]string
	applyErr error
}

func (p testParticipant) Name() string { return p.name }
func (p testParticipant) Snapshot(context.Context) (json.RawMessage, error) {
	*p.events = append(*p.events, "snapshot:"+p.name)
	return json.RawMessage(`{}`), nil
}
func (p testParticipant) Apply(context.Context) error {
	*p.events = append(*p.events, "apply:"+p.name)
	return p.applyErr
}
func (p testParticipant) Health(context.Context) error {
	*p.events = append(*p.events, "health:"+p.name)
	return nil
}
func (p testParticipant) Restore(context.Context, json.RawMessage) error {
	*p.events = append(*p.events, "restore:"+p.name)
	return nil
}

func TestExecuteRestoresAppliedParticipantsInReverseOrder(t *testing.T) {
	events := []string{}
	_, err := Execute(context.Background(), []Participant{testParticipant{"network", &events, nil}, testParticipant{"firewall", &events, errors.New("boom")}})
	if err == nil {
		t.Fatal("expected apply error")
	}
	want := []string{"snapshot:network", "snapshot:firewall", "apply:network", "health:network", "apply:firewall", "restore:firewall", "restore:network"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}
