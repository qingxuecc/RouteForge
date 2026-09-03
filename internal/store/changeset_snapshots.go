package store

import (
	"context"
	"time"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) SaveChangeSetSnapshots(ctx context.Context, id string, snapshots []domain.ChangeSetSnapshot) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record, err := findChangeSet(tx, id)
		if err != nil {
			return err
		}
		if domain.ChangeSetState(record.State) != domain.ChangeSetApplying {
			return ErrChangeSetStateConflict
		}
		if err := tx.Where("changeset_id = ?", id).Delete(&snapshotRecord{}).Error; err != nil {
			return err
		}

		rows := make([]snapshotRecord, 0, len(snapshots))
		for position, snapshot := range snapshots {
			createdAt := snapshot.CreatedAt
			if createdAt.IsZero() {
				createdAt = time.Now().UTC()
			}
			rows = append(rows, snapshotRecord{
				ChangeSetID: id,
				Position:    position,
				Participant: snapshot.Participant,
				Content:     string(snapshot.Content),
				CreatedAt:   createdAt.UTC().Format(time.RFC3339Nano),
			})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

func (r *SQLiteRepository) ChangeSetSnapshots(ctx context.Context, id string) ([]domain.ChangeSetSnapshot, error) {
	var records []snapshotRecord
	if err := r.db.WithContext(ctx).Where("changeset_id = ?", id).Order("position").Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.ChangeSetSnapshot, 0, len(records))
	for _, record := range records {
		item, err := record.toDomain()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}
