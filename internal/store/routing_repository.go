package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) PutWANGroup(ctx context.Context, expected int64, item domain.WANGroup, create bool) (int64, error) {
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
		record := wanGroupRecord{ID: item.ID, Content: string(raw)}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&wanGroupRecord{}).Where("id = ?", item.ID).Update("content", record.Content)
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

func (r *SQLiteRepository) DeleteWANGroup(ctx context.Context, expected int64, id string) (int64, error) {
	return r.deleteRoutingRecord(ctx, expected, &wanGroupRecord{}, id)
}

func (r *SQLiteRepository) PutRoutingPolicy(ctx context.Context, expected int64, item domain.RoutingPolicy, create bool) (int64, error) {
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
		record := routingPolicyRecord{ID: item.ID, Priority: item.Priority, Content: string(raw)}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&routingPolicyRecord{}).Where("id = ?", item.ID).Updates(map[string]any{"priority": item.Priority, "content": record.Content})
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

func (r *SQLiteRepository) DeleteRoutingPolicy(ctx context.Context, expected int64, id string) (int64, error) {
	return r.deleteRoutingRecord(ctx, expected, &routingPolicyRecord{}, id)
}

func (r *SQLiteRepository) deleteRoutingRecord(ctx context.Context, expected int64, model any, id string) (int64, error) {
	next := expected + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expected); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(model)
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

func readWANGroups(db *gorm.DB) ([]domain.WANGroup, error) {
	var records []wanGroupRecord
	if err := db.Order("id").Find(&records).Error; err != nil {
		return nil, err
	}
	result := make([]domain.WANGroup, 0, len(records))
	for _, record := range records {
		var item domain.WANGroup
		if err := json.Unmarshal([]byte(record.Content), &item); err != nil {
			return nil, fmt.Errorf("decode WAN group %s: %w", record.ID, err)
		}
		result = append(result, item)
	}
	return result, nil
}

func readRoutingPolicies(db *gorm.DB) ([]domain.RoutingPolicy, error) {
	var records []routingPolicyRecord
	if err := db.Order("priority, id").Find(&records).Error; err != nil {
		return nil, err
	}
	result := make([]domain.RoutingPolicy, 0, len(records))
	for _, record := range records {
		var item domain.RoutingPolicy
		if err := json.Unmarshal([]byte(record.Content), &item); err != nil {
			return nil, fmt.Errorf("decode routing policy %s: %w", record.ID, err)
		}
		result = append(result, item)
	}
	return result, nil
}
