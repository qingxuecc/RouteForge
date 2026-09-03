package service

import (
	"context"
	"encoding/json"

	"routeforge/internal/domain"
)

func recordConfigAudit(recorder AuditRecorder, ctx context.Context, action, objectType, objectID string, beforeGeneration, afterGeneration int64, err error) {
	if recorder == nil {
		return
	}
	result := "success"
	details := map[string]any{}
	event := domain.AuditEvent{
		Action: action, ObjectType: objectType, ObjectID: objectID,
		BeforeGeneration: &beforeGeneration, Result: result,
	}
	if err == nil {
		event.AfterGeneration = &afterGeneration
	} else {
		event.Result = "failure"
		details["error"] = err.Error()
	}
	event.Details, _ = json.Marshal(details)
	recorder.Record(ctx, event)
}
