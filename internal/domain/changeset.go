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
	CreatedAt            time.Time       `json:"createdAt"`
	ConfirmationDeadline *time.Time      `json:"confirmationDeadline,omitempty"`
	Failure              string          `json:"failure,omitempty"`
}

func (s ChangeSetState) Terminal() bool {
	return s == ChangeSetConfirmed || s == ChangeSetRolledBack || s == ChangeSetFailed
}
