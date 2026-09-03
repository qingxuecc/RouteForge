package service

import (
	"context"
	"encoding/json"

	"routeforge/internal/domain"
)

type AuditRecorder interface {
	Record(context.Context, domain.AuditEvent)
}

func recordChangeSetAudit(recorder AuditRecorder, ctx context.Context, action string, item domain.ChangeSet, err error) {
	if recorder == nil {
		return
	}
	result := "success"
	details := map[string]any{"state": item.State}
	if err != nil {
		result = "failure"
		details["error"] = err.Error()
	}
	raw, marshalErr := json.Marshal(details)
	if marshalErr != nil {
		raw = json.RawMessage(`{"error":"encode audit details"}`)
	}
	recorder.Record(ctx, domain.AuditEvent{
		Action:      action,
		ObjectType:  "changeset",
		ObjectID:    item.ID,
		ChangeSetID: item.ID,
		Result:      result,
		Details:     raw,
	})
}
