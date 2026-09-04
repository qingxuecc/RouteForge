package store

import (
	"context"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) CreatePortForward(ctx context.Context, expectedGeneration int64, item domain.PortForward) (int64, error) {
	record := portForwardRecordFromDomain(item)
	return r.writePortForward(ctx, expectedGeneration, func(tx *gorm.DB) error {
		return tx.Create(&record).Error
	})
}

func (r *SQLiteRepository) UpdatePortForward(ctx context.Context, expectedGeneration int64, item domain.PortForward) (int64, error) {
	record := portForwardRecordFromDomain(item)
	return r.writePortForward(ctx, expectedGeneration, func(tx *gorm.DB) error {
		result := tx.Model(&portForwardRecord{}).Where("id = ?", item.ID).Updates(map[string]any{
			"name": item.Name, "wan_interface_id": item.WANInterfaceID, "protocol": item.Protocol,
			"external_port": item.ExternalPort, "target_zone": item.TargetZone, "target_ip": item.TargetIP,
			"target_port": item.TargetPort, "updated_at": record.UpdatedAtText,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *SQLiteRepository) DeletePortForward(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	return r.writePortForward(ctx, expectedGeneration, func(tx *gorm.DB) error {
		result := tx.Where("id = ?", id).Delete(&portForwardRecord{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *SQLiteRepository) writePortForward(ctx context.Context, expectedGeneration int64, write func(*gorm.DB) error) (int64, error) {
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

func readPortForwards(db *gorm.DB) ([]domain.PortForward, error) {
	var records []portForwardRecord
	if err := db.Order("name, id").Find(&records).Error; err != nil {
		return nil, err
	}
	result := make([]domain.PortForward, 0, len(records))
	for _, record := range records {
		item, err := record.toDomain()
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
