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
	Actor                string          `json:"actor"`
	SessionID            string          `json:"-"`
	CreatedAt            time.Time       `json:"createdAt"`
	ConfirmationDeadline *time.Time      `json:"confirmationDeadline,omitempty"`
	Failure              string          `json:"failure,omitempty"`
}

type AuditEvent struct {
	ID               string          `json:"id"`
	CreatedAt        time.Time       `json:"createdAt"`
	Actor            string          `json:"actor"`
	Source           string          `json:"source"`
	RequestID        string          `json:"requestId"`
	Action           string          `json:"action"`
	ObjectType       string          `json:"objectType"`
	ObjectID         string          `json:"objectId"`
	ChangeSetID      string          `json:"changeSetId,omitempty"`
	BeforeGeneration *int64          `json:"beforeGeneration,omitempty"`
	AfterGeneration  *int64          `json:"afterGeneration,omitempty"`
	Result           string          `json:"result"`
	Details          json.RawMessage `json:"details,omitempty"`
}

type ManagementSession struct {
	ID                string
	AccountID         int
	TokenHash         string
	CSRFHash          string
	Actor             string
	Source            string
	CreatedAt         time.Time
	LastSeenAt        time.Time
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
}

type AdminAccount struct {
	ID           int       `json:"-"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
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
