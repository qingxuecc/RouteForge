package store

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) UplinkSecretEnvelope(ctx context.Context, id string) (domain.EncryptedSecret, error) {
	var record uplinkRecord
	if err := r.db.WithContext(ctx).Select("secret_key_id", "secret_ciphertext").Where("id = ?", id).Take(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return domain.EncryptedSecret{}, ErrNotFound
		}
		return domain.EncryptedSecret{}, err
	}
	return domain.EncryptedSecret{KeyID: record.SecretKeyID, Ciphertext: append([]byte(nil), record.SecretCiphertext...)}, nil
}

func (r *SQLiteRepository) CreateUplink(ctx context.Context, expected int64, uplink domain.Uplink, secret domain.EncryptedSecret) (int64, error) {
	return r.writeUplink(ctx, expected, uplink, secret, true)
}

func (r *SQLiteRepository) UpdateUplink(ctx context.Context, expected int64, uplink domain.Uplink, secret domain.EncryptedSecret) (int64, error) {
	return r.writeUplink(ctx, expected, uplink, secret, false)
}

func (r *SQLiteRepository) writeUplink(ctx context.Context, expected int64, uplink domain.Uplink, secret domain.EncryptedSecret, create bool) (int64, error) {
	raw, err := json.Marshal(uplink)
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
		record := uplinkRecord{ID: uplink.ID, Type: string(uplink.Type), InterfaceID: uplink.InterfaceID, Content: string(raw), SecretKeyID: secret.KeyID, SecretCiphertext: secret.Ciphertext}
		if create {
			err = tx.Create(&record).Error
		} else {
			result := tx.Model(&uplinkRecord{}).Where("id = ?", uplink.ID).Updates(map[string]any{
				"type": record.Type, "interface_id": record.InterfaceID, "content": record.Content,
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
		return tx.Model(&configStateRecord{}).Where("id = 1").Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) DeleteUplink(ctx context.Context, expected int64, id string) (int64, error) {
	next := expected + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expected); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&uplinkRecord{})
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

func readUplinks(db *gorm.DB) ([]domain.Uplink, error) {
	var records []uplinkRecord
	if err := db.Select("id", "content").Order("id").Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.Uplink, 0, len(records))
	for _, record := range records {
		var item domain.Uplink
		if err := json.Unmarshal([]byte(record.Content), &item); err != nil {
			return nil, fmt.Errorf("decode uplink %s: %w", record.ID, err)
		}
		items = append(items, item)
	}
	return items, nil
}
