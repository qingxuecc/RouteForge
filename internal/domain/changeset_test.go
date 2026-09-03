package domain

import "testing"

func TestChangeSetStateTransitions(t *testing.T) {
	allowed := []struct {
		from ChangeSetState
		to   ChangeSetState
	}{
		{ChangeSetValidated, ChangeSetApplying},
		{ChangeSetApplying, ChangeSetPendingConfirmation},
		{ChangeSetApplying, ChangeSetRollingBack},
		{ChangeSetPendingConfirmation, ChangeSetConfirmed},
		{ChangeSetPendingConfirmation, ChangeSetRollingBack},
		{ChangeSetRollingBack, ChangeSetRolledBack},
		{ChangeSetRollingBack, ChangeSetFailed},
	}
	for _, transition := range allowed {
		if !transition.from.CanTransitionTo(transition.to) {
			t.Errorf("expected %s -> %s to be allowed", transition.from, transition.to)
		}
	}
	if ChangeSetConfirmed.CanTransitionTo(ChangeSetApplying) {
		t.Fatal("terminal changeset must not transition")
	}
	if ChangeSetValidated.CanTransitionTo(ChangeSetConfirmed) {
		t.Fatal("validated changeset must apply before confirmation")
	}
}

func TestChangeSetStateClassification(t *testing.T) {
	if !ChangeSetApplying.Active() || !ChangeSetPendingConfirmation.Active() || !ChangeSetRollingBack.Active() {
		t.Fatal("expected in-progress states to be active")
	}
	if ChangeSetValidated.Active() || ChangeSetConfirmed.Active() {
		t.Fatal("validated and terminal states must not be active")
	}
	if !ChangeSetConfirmed.Terminal() || !ChangeSetRolledBack.Terminal() || !ChangeSetFailed.Terminal() {
		t.Fatal("expected final states to be terminal")
	}
}
