package transaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const rollbackTimeout = 30 * time.Second

// Participant owns one recoverable system boundary. Every participant must
// snapshot before any mutation occurs and restore independently on failure.
type Participant interface {
	Name() string
	Snapshot(context.Context) (json.RawMessage, error)
	Apply(context.Context) error
	Health(context.Context) error
	Restore(context.Context, json.RawMessage) error
}

type Snapshot struct {
	Participant string          `json:"participant"`
	Content     json.RawMessage `json:"content"`
}

// ExecutionError distinguishes the primary apply/health failure from a
// possible rollback failure so the ChangeSet state can reflect recovery.
type ExecutionError struct {
	Cause        error
	RestoreError error
}

func (e *ExecutionError) Error() string {
	if e.RestoreError == nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("%v\nrollback incomplete: %v", e.Cause, e.RestoreError)
}

func (e *ExecutionError) Unwrap() []error {
	if e.RestoreError == nil {
		return []error{e.Cause}
	}
	return []error{e.Cause, e.RestoreError}
}

// Execute takes all snapshots first, applies in order, and restores in reverse
// on either apply or health failure. It is deliberately independent of HTTP.
func Execute(ctx context.Context, participants []Participant) ([]Snapshot, error) {
	snapshots, err := Capture(ctx, participants)
	if err != nil {
		return snapshots, err
	}
	return snapshots, Apply(ctx, participants, snapshots)
}

// Capture reads every recovery boundary without mutating the host. Callers
// that need crash-safe execution must persist the returned snapshots before
// invoking Apply.
func Capture(ctx context.Context, participants []Participant) ([]Snapshot, error) {
	snapshots := make([]Snapshot, 0, len(participants))
	for _, participant := range participants {
		content, err := participant.Snapshot(ctx)
		if err != nil {
			return snapshots, fmt.Errorf("snapshot %s: %w", participant.Name(), err)
		}
		snapshots = append(snapshots, Snapshot{Participant: participant.Name(), Content: content})
	}
	return snapshots, nil
}

// Apply mutates participants in order and restores the successfully reached
// prefix in reverse order if apply or health checking fails.
func Apply(ctx context.Context, participants []Participant, snapshots []Snapshot) error {
	if err := validateSnapshots(participants, snapshots); err != nil {
		return err
	}
	for index, participant := range participants {
		if err := participant.Apply(ctx); err != nil {
			applyErr := fmt.Errorf("apply %s: %w", participant.Name(), err)
			return executionError(applyErr, rollback(ctx, participants[:index+1], snapshots[:index+1]))
		}
		if err := participant.Health(ctx); err != nil {
			healthErr := fmt.Errorf("health %s: %w", participant.Name(), err)
			return executionError(healthErr, rollback(ctx, participants[:index+1], snapshots[:index+1]))
		}
	}
	return nil
}

func Restore(ctx context.Context, participants []Participant, snapshots []Snapshot) error {
	if err := validateSnapshots(participants, snapshots); err != nil {
		return err
	}
	return rollback(ctx, participants, snapshots)
}

func validateSnapshots(participants []Participant, snapshots []Snapshot) error {
	if len(participants) != len(snapshots) {
		return fmt.Errorf("participant and snapshot counts differ")
	}
	for index := range participants {
		if participants[index].Name() != snapshots[index].Participant {
			return fmt.Errorf("snapshot %d belongs to %s, want %s", index, snapshots[index].Participant, participants[index].Name())
		}
	}
	return nil
}

func rollback(ctx context.Context, participants []Participant, snapshots []Snapshot) error {
	// A dropped HTTP request or failed health-check deadline must not cancel
	// recovery after host mutation has begun. Bound the detached context so a
	// stuck system command still terminates.
	recoveryContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	var restoreErrors []error
	for index := len(participants) - 1; index >= 0; index-- {
		if err := participants[index].Restore(recoveryContext, snapshots[index].Content); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("restore %s: %w", participants[index].Name(), err))
		}
	}
	return errors.Join(restoreErrors...)
}

func executionError(cause, restoreErr error) error {
	return &ExecutionError{Cause: cause, RestoreError: restoreErr}
}
