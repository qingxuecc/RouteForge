package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) PutQoSPolicy(ctx context.Context, expected int64, item domain.QoSPolicy, create bool) (int64, error) {
	raw, err := json.Marshal(item)
	if err != nil {
		return 0, err
	}
	next := expected + 1
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expected); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		record := qosPolicyRecord{ID: item.ID, UplinkID: item.UplinkID, Content: string(raw)}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&qosPolicyRecord{}).Where("id = ?", item.ID).Updates(map[string]any{"uplink_id": item.UplinkID, "content": record.Content})
			err = result.Error
			if err == nil && result.RowsAffected == 0 {
				err = ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = 1").Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) DeleteQoSPolicy(ctx context.Context, expected int64, id string) (int64, error) {
	next := expected + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expected); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&qosPolicyRecord{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Model(&configStateRecord{}).Where("id = 1").Update("generation", next).Error
	})
	return next, err
}

func readQoSPolicies(db *gorm.DB) ([]domain.QoSPolicy, error) {
	var records []qosPolicyRecord
	if err := db.Order("id").Find(&records).Error; err != nil {
		return nil, err
	}
	result := make([]domain.QoSPolicy, 0, len(records))
	for _, record := range records {
		var item domain.QoSPolicy
		if err := json.Unmarshal([]byte(record.Content), &item); err != nil {
			return nil, fmt.Errorf("decode QoS policy %s: %w", record.ID, err)
		}
		result = append(result, item)
	}
	return result, nil
}
