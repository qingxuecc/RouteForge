package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

// AdoptNetworkBridge atomically records newly discovered physical ports and
// creates or updates the reverse-modelled segment. A single generation bump
// ensures a ChangeSet can never observe only half of an adoption.
func (r *SQLiteRepository) AdoptNetworkBridge(ctx context.Context, expectedGeneration int64, segment domain.NetworkSegment, interfaces []domain.ManagedInterface) (int64, error) {
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		for _, item := range interfaces {
			record, err := managedInterfaceRecordFromDomain(item)
			if err != nil {
				return err
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		}
		raw, err := json.Marshal(segment)
		if err != nil {
			return err
		}
		record := networkSegmentRecord{ID: segment.ID, Kind: string(segment.Kind), BridgeName: segment.BridgeName, Content: string(raw)}
		var count int64
		if err := tx.Model(&networkSegmentRecord{}).Where("id = ?", segment.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		} else if err := tx.Model(&networkSegmentRecord{}).Where("id = ?", segment.ID).Updates(map[string]any{
			"kind": record.Kind, "bridge_name": record.BridgeName, "content": record.Content,
		}).Error; err != nil {
			return err
		}
		if segment.ID == "lan" {
			if segment.Kind != domain.SegmentLAN {
				return ErrDefaultSegment
			}
			if err := updateLegacyLANAdapter(tx, segment); err != nil {
				return err
			}
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) CreateNetworkSegment(ctx context.Context, expectedGeneration int64, segment domain.NetworkSegment) (int64, error) {
	return r.writeNetworkSegment(ctx, expectedGeneration, segment, true)
}

func (r *SQLiteRepository) UpdateNetworkSegment(ctx context.Context, expectedGeneration int64, segment domain.NetworkSegment) (int64, error) {
	return r.writeNetworkSegment(ctx, expectedGeneration, segment, false)
}

func (r *SQLiteRepository) writeNetworkSegment(ctx context.Context, expectedGeneration int64, segment domain.NetworkSegment, create bool) (int64, error) {
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		raw, err := json.Marshal(segment)
		if err != nil {
			return err
		}
		record := networkSegmentRecord{ID: segment.ID, Kind: string(segment.Kind), BridgeName: segment.BridgeName, Content: string(raw)}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&networkSegmentRecord{}).Where("id = ?", segment.ID).Updates(map[string]any{
				"kind": record.Kind, "bridge_name": record.BridgeName, "content": record.Content,
			})
			err = result.Error
			if err == nil && result.RowsAffected == 0 {
				err = ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		if segment.ID == "lan" {
			if segment.Kind != domain.SegmentLAN {
				return ErrDefaultSegment
			}
			if err := updateLegacyLANAdapter(tx, segment); err != nil {
				return err
			}
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) DeleteNetworkSegment(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	if id == "lan" {
		return 0, ErrDefaultSegment
	}
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&networkSegmentRecord{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func readNetworkSegments(db *gorm.DB) ([]domain.NetworkSegment, error) {
	var records []networkSegmentRecord
	if err := db.Order("id").Find(&records).Error; err != nil {
		return nil, err
	}
	segments := make([]domain.NetworkSegment, 0, len(records))
	for _, record := range records {
		var segment domain.NetworkSegment
		if err := json.Unmarshal([]byte(record.Content), &segment); err != nil {
			return nil, fmt.Errorf("decode network segment %s: %w", record.ID, err)
		}
		segments = append(segments, segment)
	}
	return segments, nil
}

func upsertNetworkSegment(tx *gorm.DB, segment domain.NetworkSegment) error {
	raw, err := json.Marshal(segment)
	if err != nil {
		return err
	}
	return tx.Model(&networkSegmentRecord{}).Where("id = ?", segment.ID).Updates(map[string]any{
		"kind": string(segment.Kind), "bridge_name": segment.BridgeName, "content": string(raw),
	}).Error
}

func updateLegacyLANAdapter(tx *gorm.DB, segment domain.NetworkSegment) error {
	settings, err := readNetworkSettings(tx)
	if err != nil {
		return err
	}
	ports := make([]string, 0, len(segment.Attachments))
	for _, attachment := range segment.Attachments {
		if attachment.Mode == domain.AttachmentAccess {
			ports = append(ports, attachment.InterfaceID)
		}
	}
	settings.LAN = domain.LANConfig{BridgeName: segment.BridgeName, CIDR: segment.IPv4CIDR, PortInterfaceIDs: ports}
	settings.DHCP = segment.DHCP
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return tx.Model(&networkSettingsRecord{}).Where("id = ?", 1).Update("content", string(raw)).Error
}
