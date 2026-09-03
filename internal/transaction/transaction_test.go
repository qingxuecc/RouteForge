package transaction

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type testParticipant struct {
	name       string
	events     *[]string
	applyErr   error
	restoreErr error
	restoreCtx *error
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
func (p testParticipant) Restore(ctx context.Context, _ json.RawMessage) error {
	*p.events = append(*p.events, "restore:"+p.name)
	if p.restoreCtx != nil {
		*p.restoreCtx = ctx.Err()
	}
	return p.restoreErr
}

func TestExecuteRestoresAppliedParticipantsInReverseOrder(t *testing.T) {
	events := []string{}
	_, err := Execute(context.Background(), []Participant{
		testParticipant{name: "network", events: &events},
		testParticipant{name: "firewall", events: &events, applyErr: errors.New("boom")},
	})
	if err == nil {
		t.Fatal("expected apply error")
	}
	want := []string{"snapshot:network", "snapshot:firewall", "apply:network", "health:network", "apply:firewall", "restore:firewall", "restore:network"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestExecuteReportsRollbackFailures(t *testing.T) {
	events := []string{}
	_, err := Execute(context.Background(), []Participant{
		testParticipant{name: "network", events: &events, restoreErr: errors.New("restore boom")},
		testParticipant{name: "firewall", events: &events, applyErr: errors.New("apply boom")},
	})
	if err == nil {
		t.Fatal("expected execution error")
	}
	if !strings.Contains(err.Error(), "apply firewall") || !strings.Contains(err.Error(), "restore network") {
		t.Fatalf("error = %q, want apply and restore failures", err)
	}
}

func TestRestoreReportsAllFailuresAndContinues(t *testing.T) {
	events := []string{}
	participants := []Participant{
		testParticipant{name: "network", events: &events, restoreErr: errors.New("network boom")},
		testParticipant{name: "firewall", events: &events, restoreErr: errors.New("firewall boom")},
	}
	snapshots := []Snapshot{{Participant: "network", Content: json.RawMessage(`{}`)}, {Participant: "firewall", Content: json.RawMessage(`{}`)}}
	err := Restore(context.Background(), participants, snapshots)
	if err == nil {
		t.Fatal("expected restore error")
	}
	want := []string{"restore:firewall", "restore:network"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if !strings.Contains(err.Error(), "restore firewall") || !strings.Contains(err.Error(), "restore network") {
		t.Fatalf("error = %q, want both restore failures", err)
	}
}

func TestApplyRejectsMismatchedSnapshotsBeforeMutation(t *testing.T) {
	events := []string{}
	participants := []Participant{testParticipant{name: "network", events: &events}}
	err := Apply(context.Background(), participants, []Snapshot{{Participant: "firewall", Content: json.RawMessage(`{}`)}})
	if err == nil {
		t.Fatal("expected snapshot mismatch")
	}
	if len(events) != 0 {
		t.Fatalf("events = %#v, expected no host mutation", events)
	}
}

func TestApplyUsesDetachedBoundedContextForAutomaticRollback(t *testing.T) {
	events := []string{}
	var restoreContextError error
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	participants := []Participant{testParticipant{
		name:       "network",
		events:     &events,
		applyErr:   context.Canceled,
		restoreCtx: &restoreContextError,
	}}
	err := Apply(ctx, participants, []Snapshot{{Participant: "network", Content: json.RawMessage(`{}`)}})
	if err == nil {
		t.Fatal("expected apply failure")
	}
	if restoreContextError != nil {
		t.Fatalf("restore context was already canceled: %v", restoreContextError)
	}
	if len(events) != 2 || events[1] != "restore:network" {
		t.Fatalf("events = %#v", events)
	}
}
