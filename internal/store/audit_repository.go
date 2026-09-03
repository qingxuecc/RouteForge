package store

import (
	"context"
	"encoding/json"
	"time"

	"routeforge/internal/domain"
)

type auditEventRecord struct {
	ID               string `gorm:"column:id;primaryKey"`
	CreatedAt        string `gorm:"column:created_at;not null"`
	Actor            string `gorm:"column:actor;not null"`
	Source           string `gorm:"column:source;not null"`
	RequestID        string `gorm:"column:request_id;not null"`
	Action           string `gorm:"column:action;not null"`
	ObjectType       string `gorm:"column:object_type;not null"`
	ObjectID         string `gorm:"column:object_id;not null"`
	ChangeSetID      string `gorm:"column:changeset_id;not null"`
	BeforeGeneration *int64 `gorm:"column:before_generation"`
	AfterGeneration  *int64 `gorm:"column:after_generation"`
	Result           string `gorm:"column:result;not null"`
	Details          string `gorm:"column:details;not null"`
}

func (auditEventRecord) TableName() string { return "audit_events" }

func (r *SQLiteRepository) CreateAuditEvent(ctx context.Context, event domain.AuditEvent) error {
	details := event.Details
	if len(details) == 0 {
		details = json.RawMessage(`{}`)
	}
	return r.db.WithContext(ctx).Create(&auditEventRecord{
		ID:               event.ID,
		CreatedAt:        event.CreatedAt.UTC().Format(time.RFC3339Nano),
		Actor:            event.Actor,
		Source:           event.Source,
		RequestID:        event.RequestID,
		Action:           event.Action,
		ObjectType:       event.ObjectType,
		ObjectID:         event.ObjectID,
		ChangeSetID:      event.ChangeSetID,
		BeforeGeneration: event.BeforeGeneration,
		AfterGeneration:  event.AfterGeneration,
		Result:           event.Result,
		Details:          string(details),
	}).Error
}

func (r *SQLiteRepository) AuditEvents(ctx context.Context, limit int) ([]domain.AuditEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	var records []auditEventRecord
	if err := r.db.WithContext(ctx).Order("created_at DESC, id DESC").Limit(limit).Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.AuditEvent, 0, len(records))
	for _, record := range records {
		createdAt, err := parseTime(record.CreatedAt)
		if err != nil {
			return nil, err
		}
		items = append(items, domain.AuditEvent{
			ID:               record.ID,
			CreatedAt:        createdAt,
			Actor:            record.Actor,
			Source:           record.Source,
			RequestID:        record.RequestID,
			Action:           record.Action,
			ObjectType:       record.ObjectType,
			ObjectID:         record.ObjectID,
			ChangeSetID:      record.ChangeSetID,
			BeforeGeneration: record.BeforeGeneration,
			AfterGeneration:  record.AfterGeneration,
			Result:           record.Result,
			Details:          json.RawMessage(record.Details),
		})
	}
	return items, nil
}
