package audit

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

const recordTimeout = 2 * time.Second

var inlineSecret = regexp.MustCompile(`(?i)(password|token|secret|authorization|cookie|pppoe)(\s*[:=]\s*|\s+)[^\s,;]+`)

type Repository interface {
	CreateAuditEvent(context.Context, domain.AuditEvent) error
	AuditEvents(context.Context, int) ([]domain.AuditEvent, error)
}

// Recorder deliberately treats persistence as best effort. A failed audit
// write is logged, but can never prevent a network rollback from completing.
type Recorder struct {
	repository Repository
	logger     *slog.Logger
	now        func() time.Time
}

func NewRecorder(repository Repository, logger *slog.Logger) *Recorder {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Recorder{repository: repository, logger: logger, now: time.Now}
}

func (r *Recorder) Record(ctx context.Context, event domain.AuditEvent) {
	if r == nil || r.repository == nil {
		return
	}
	principal := security.PrincipalFromContext(ctx)
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = r.now().UTC()
	}
	if event.Actor == "" {
		event.Actor = principal.Actor
	}
	if event.Source == "" {
		event.Source = principal.Source
	}
	if event.RequestID == "" {
		event.RequestID = principal.RequestID
	}
	event.Details = Redact(event.Details)
	recordContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := r.repository.CreateAuditEvent(recordContext, event); err != nil {
		r.logger.Error("persist audit event", "action", event.Action, "object_id", event.ObjectID, "error", redactText(err.Error()))
	}
}

func (r *Recorder) List(ctx context.Context, limit int) ([]domain.AuditEvent, error) {
	return r.repository.AuditEvents(ctx, limit)
}

func Redact(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		encoded, _ := json.Marshal(map[string]string{"message": redactText(string(raw))})
		return encoded
	}
	encoded, err := json.Marshal(redactValue(value))
	if err != nil {
		return json.RawMessage(`{"message":"[redacted]"}`)
	}
	return encoded
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, child := range typed {
			if sensitiveKey(key) {
				result[key] = "[redacted]"
			} else {
				result[key] = redactValue(child)
			}
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, child := range typed {
			result[index] = redactValue(child)
		}
		return result
	case string:
		return redactText(typed)
	default:
		return value
	}
}

func sensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
	for _, fragment := range []string{"password", "token", "secret", "credential", "authorization", "cookie", "pppoe"} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}

func redactText(value string) string {
	return inlineSecret.ReplaceAllString(value, "$1=[redacted]")
}
