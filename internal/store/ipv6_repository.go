package store

import (
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"routeforge/internal/domain"
)

func (r *SQLiteRepository) UpdateIPv6Config(ctx context.Context, expected int64, config domain.IPv6Config) (int64, error) {
	raw, err := json.Marshal(config)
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
		result := tx.Model(&ipv6ConfigRecord{}).Where("id = 1").Update("content", string(raw))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return tx.Model(&configStateRecord{}).Where("id = 1").Update("generation", next).Error
	})
	return next, err
}

func readIPv6Config(db *gorm.DB) (domain.IPv6Config, error) {
	var record ipv6ConfigRecord
	if err := db.Where("id = 1").Take(&record).Error; err != nil {
		return domain.IPv6Config{}, err
	}
	var config domain.IPv6Config
	if err := json.Unmarshal([]byte(record.Content), &config); err != nil {
		return config, fmt.Errorf("decode IPv6 config: %w", err)
	}
	return config, nil
}
