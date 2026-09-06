package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) Snapshot(ctx context.Context) (domain.ConfigSnapshot, error) {
	var result domain.ConfigSnapshot
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		generation, err := currentGeneration(tx)
		if err != nil {
			return err
		}
		settings, err := readNetworkSettings(tx)
		if err != nil {
			return err
		}
		var records []managedInterfaceRecord
		if err := tx.Order("display_name").Find(&records).Error; err != nil {
			return err
		}
		portForwards, err := readPortForwards(tx)
		if err != nil {
			return err
		}
		trafficRules, err := readTrafficRules(tx)
		if err != nil {
			return err
		}
		segments, err := readNetworkSegments(tx)
		if err != nil {
			return err
		}
		wireGuardTunnels, err := readWireGuardTunnels(tx)
		if err != nil {
			return err
		}
		ipv6, err := readIPv6Config(tx)
		if err != nil {
			return err
		}
		uplinks, err := readUplinks(tx)
		if err != nil {
			return err
		}
		wanGroups, err := readWANGroups(tx)
		if err != nil {
			return err
		}
		routingPolicies, err := readRoutingPolicies(tx)
		if err != nil {
			return err
		}
		qosPolicies, err := readQoSPolicies(tx)
		if err != nil {
			return err
		}
		result = domain.ConfigSnapshot{
			Generation: generation, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
			Interfaces: make([]domain.ManagedInterface, 0, len(records)), PortForwards: portForwards, TrafficRules: trafficRules, Segments: segments, WireGuardTunnels: wireGuardTunnels, IPv6: ipv6, Uplinks: uplinks, WANGroups: wanGroups, RoutingPolicies: routingPolicies, QoSPolicies: qosPolicies,
		}
		for _, record := range records {
			item, err := record.toDomain()
			if err != nil {
				return err
			}
			result.Interfaces = append(result.Interfaces, item)
		}
		return nil
	})
	return result, err
}

func (r *SQLiteRepository) NetworkSettings(ctx context.Context) (domain.NetworkSettings, error) {
	return readNetworkSettings(r.db.WithContext(ctx))
}

func (r *SQLiteRepository) UpdateNetworkSettings(ctx context.Context, expectedGeneration int64, settings domain.NetworkSettings) (int64, error) {
	raw, err := json.Marshal(settings)
	if err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		update := tx.Model(&networkSettingsRecord{}).Where("id = ?", 1).Update("content", string(raw))
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrNotFound
		}
		if err := upsertNetworkSegment(tx, defaultLANSegment(settings)); err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) Create(ctx context.Context, expectedGeneration int64, item domain.ManagedInterface) (int64, error) {
	record, err := managedInterfaceRecordFromDomain(item)
	if err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) Delete(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&managedInterfaceRecord{})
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

func currentGeneration(db *gorm.DB) (int64, error) {
	var state configStateRecord
	if err := db.Where("id = ?", 1).Take(&state).Error; err != nil {
		return 0, err
	}
	return state.Generation, nil
}

func requireGeneration(db *gorm.DB, expected int64) error {
	actual, err := currentGeneration(db)
	if err != nil {
		return err
	}
	if actual != expected {
		return ErrGenerationConflict
	}
	return nil
}

func requireNoActiveChangeSet(db *gorm.DB) error {
	var active int64
	if err := db.Model(&changeSetRecord{}).Where("state IN ?", activeChangeSetStates).Count(&active).Error; err != nil {
		return err
	}
	if active > 0 {
		return ErrActiveChangeSet
	}
	return nil
}

func readNetworkSettings(db *gorm.DB) (domain.NetworkSettings, error) {
	var record networkSettingsRecord
	if err := db.Where("id = ?", 1).Take(&record).Error; err != nil {
		return domain.NetworkSettings{}, err
	}
	var settings domain.NetworkSettings
	if err := json.Unmarshal([]byte(record.Content), &settings); err != nil {
		return domain.NetworkSettings{}, fmt.Errorf("decode network settings: %w", err)
	}
	return settings, nil
}
