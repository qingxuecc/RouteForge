package store

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) CreateTrafficRule(ctx context.Context, expectedGeneration int64, item domain.TrafficRule) (int64, error) {
	record, err := trafficRuleRecordFromDomain(item)
	if err != nil {
		return 0, err
	}
	return r.writeTrafficRule(ctx, expectedGeneration, func(tx *gorm.DB) error { return tx.Create(&record).Error })
}

func (r *SQLiteRepository) UpdateTrafficRule(ctx context.Context, expectedGeneration int64, item domain.TrafficRule) (int64, error) {
	record, err := trafficRuleRecordFromDomain(item)
	if err != nil {
		return 0, err
	}
	return r.writeTrafficRule(ctx, expectedGeneration, func(tx *gorm.DB) error {
		result := tx.Model(&trafficRuleRecord{}).Where("id = ?", item.ID).Updates(map[string]any{"priority": item.Priority, "content": record.Content})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *SQLiteRepository) DeleteTrafficRule(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	return r.writeTrafficRule(ctx, expectedGeneration, func(tx *gorm.DB) error {
		result := tx.Where("id = ?", id).Delete(&trafficRuleRecord{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *SQLiteRepository) writeTrafficRule(ctx context.Context, expectedGeneration int64, write func(*gorm.DB) error) (int64, error) {
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		if err := write(tx); err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func readTrafficRules(db *gorm.DB) ([]domain.TrafficRule, error) {
	var records []trafficRuleRecord
	if err := db.Order("priority, id").Find(&records).Error; err != nil {
		return nil, err
	}
	result := make([]domain.TrafficRule, 0, len(records))
	for _, record := range records {
		var item domain.TrafficRule
		if err := json.Unmarshal([]byte(record.Content), &item); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func trafficRuleRecordFromDomain(item domain.TrafficRule) (trafficRuleRecord, error) {
	raw, err := json.Marshal(item)
	return trafficRuleRecord{ID: item.ID, Priority: item.Priority, Content: string(raw)}, err
}
