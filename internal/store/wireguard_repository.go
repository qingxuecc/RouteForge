package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) WireGuardSecretEnvelope(ctx context.Context, id string) (domain.EncryptedSecret, error) {
	var record wireGuardTunnelRecord
	if err := r.db.WithContext(ctx).Select("secret_key_id", "secret_ciphertext").Where("id = ?", id).Take(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return domain.EncryptedSecret{}, ErrNotFound
		}
		return domain.EncryptedSecret{}, err
	}
	return domain.EncryptedSecret{KeyID: record.SecretKeyID, Ciphertext: append([]byte(nil), record.SecretCiphertext...)}, nil
}

func (r *SQLiteRepository) NetworkSecretKeyIDs(ctx context.Context) ([]string, error) {
	var keyIDs []string
	if err := r.db.WithContext(ctx).Raw(`SELECT DISTINCT secret_key_id FROM (
		SELECT secret_key_id FROM wireguard_tunnels WHERE secret_key_id <> ''
		UNION ALL SELECT secret_key_id FROM uplinks WHERE secret_key_id <> ''
	) ORDER BY secret_key_id`).Scan(&keyIDs).Error; err != nil {
		return nil, err
	}
	return keyIDs, nil
}

func (r *SQLiteRepository) CreateWireGuardTunnel(ctx context.Context, expected int64, tunnel domain.WireGuardTunnel, secret domain.EncryptedSecret) (int64, error) {
	return r.writeWireGuardTunnel(ctx, expected, tunnel, secret, true)
}

func (r *SQLiteRepository) UpdateWireGuardTunnel(ctx context.Context, expected int64, tunnel domain.WireGuardTunnel, secret domain.EncryptedSecret) (int64, error) {
	return r.writeWireGuardTunnel(ctx, expected, tunnel, secret, false)
}

func (r *SQLiteRepository) writeWireGuardTunnel(ctx context.Context, expected int64, tunnel domain.WireGuardTunnel, secret domain.EncryptedSecret, create bool) (int64, error) {
	raw, err := json.Marshal(tunnel)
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
		record := wireGuardTunnelRecord{ID: tunnel.ID, InterfaceName: tunnel.InterfaceName, ListenPort: tunnel.ListenPort, Content: string(raw), SecretKeyID: secret.KeyID, SecretCiphertext: secret.Ciphertext}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&wireGuardTunnelRecord{}).Where("id = ?", tunnel.ID).Updates(map[string]any{
				"interface_name": record.InterfaceName, "listen_port": record.ListenPort, "content": record.Content,
				"secret_key_id": record.SecretKeyID, "secret_ciphertext": record.SecretCiphertext,
			})
			err = result.Error
			if err == nil && result.RowsAffected == 0 {
				err = ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) DeleteWireGuardTunnel(ctx context.Context, expected int64, id string) (int64, error) {
	next := expected + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expected); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&wireGuardTunnelRecord{})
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

func readWireGuardTunnels(db *gorm.DB) ([]domain.WireGuardTunnel, error) {
	var records []wireGuardTunnelRecord
	if err := db.Select("id", "content").Order("id").Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.WireGuardTunnel, 0, len(records))
	for _, record := range records {
		var tunnel domain.WireGuardTunnel
		if err := json.Unmarshal([]byte(record.Content), &tunnel); err != nil {
			return nil, fmt.Errorf("decode WireGuard tunnel %s: %w", record.ID, err)
		}
		items = append(items, tunnel)
	}
	return items, nil
}
