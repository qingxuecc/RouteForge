package transaction

import (
	"context"
	"encoding/json"
	"fmt"
)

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

// Execute takes all snapshots first, applies in order, and restores in reverse
// on either apply or health failure. It is deliberately independent of HTTP.
func Execute(ctx context.Context, participants []Participant) ([]Snapshot, error) {
	snapshots := make([]Snapshot, 0, len(participants))
	for _, participant := range participants {
		content, err := participant.Snapshot(ctx)
		if err != nil {
			return snapshots, fmt.Errorf("snapshot %s: %w", participant.Name(), err)
		}
		snapshots = append(snapshots, Snapshot{Participant: participant.Name(), Content: content})
	}
	for index, participant := range participants {
		if err := participant.Apply(ctx); err != nil {
			rollback(ctx, participants[:index+1], snapshots[:index+1])
			return snapshots, fmt.Errorf("apply %s: %w", participant.Name(), err)
		}
		if err := participant.Health(ctx); err != nil {
			rollback(ctx, participants[:index+1], snapshots[:index+1])
			return snapshots, fmt.Errorf("health %s: %w", participant.Name(), err)
		}
	}
	return snapshots, nil
}

func Restore(ctx context.Context, participants []Participant, snapshots []Snapshot) error {
	if len(participants) != len(snapshots) {
		return fmt.Errorf("participant and snapshot counts differ")
	}
	rollback(ctx, participants, snapshots)
	return nil
}

func rollback(ctx context.Context, participants []Participant, snapshots []Snapshot) {
	for index := len(participants) - 1; index >= 0; index-- {
		_ = participants[index].Restore(ctx, snapshots[index].Content)
	}
}
