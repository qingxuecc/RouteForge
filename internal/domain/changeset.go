package domain

import (
	"encoding/json"
	"time"
)

type ChangeSetState string

const (
	ChangeSetValidated           ChangeSetState = "validated"
	ChangeSetApplying            ChangeSetState = "applying"
	ChangeSetPendingConfirmation ChangeSetState = "pending_confirmation"
	ChangeSetConfirmed           ChangeSetState = "confirmed"
	ChangeSetRollingBack         ChangeSetState = "rolling_back"
	ChangeSetRolledBack          ChangeSetState = "rolled_back"
	ChangeSetFailed              ChangeSetState = "failed"
)

type ChangeSet struct {
	ID                   string          `json:"id"`
	BaseGeneration       int64           `json:"baseGeneration"`
	State                ChangeSetState  `json:"state"`
	Plan                 json.RawMessage `json:"plan"`
	Config               json.RawMessage `json:"config"`
	WarningsAcknowledged bool            `json:"warningsAcknowledged"`
	CreatedAt            time.Time       `json:"createdAt"`
	ConfirmationDeadline *time.Time      `json:"confirmationDeadline,omitempty"`
	Failure              string          `json:"failure,omitempty"`
}

func (s ChangeSetState) Terminal() bool {
	return s == ChangeSetConfirmed || s == ChangeSetRolledBack || s == ChangeSetFailed
}

func (s ChangeSetState) Active() bool {
	return s == ChangeSetApplying || s == ChangeSetPendingConfirmation || s == ChangeSetRollingBack
}

func (s ChangeSetState) CanTransitionTo(next ChangeSetState) bool {
	switch s {
	case ChangeSetValidated:
		return next == ChangeSetApplying
	case ChangeSetApplying:
		return next == ChangeSetPendingConfirmation || next == ChangeSetRollingBack || next == ChangeSetFailed
	case ChangeSetPendingConfirmation:
		return next == ChangeSetConfirmed || next == ChangeSetRollingBack
	case ChangeSetRollingBack:
		return next == ChangeSetRolledBack || next == ChangeSetFailed
	default:
		return false
	}
}

type ChangeSetSnapshot struct {
	ChangeSetID string          `json:"changeSetId"`
	Position    int             `json:"position"`
	Participant string          `json:"participant"`
	Content     json.RawMessage `json:"content"`
	CreatedAt   time.Time       `json:"createdAt"`
}
