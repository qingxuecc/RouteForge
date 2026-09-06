package maintenance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gorm.io/gorm"

	"routeforge/internal/domain"
	"routeforge/internal/processlock"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

type encryptedSecretRow struct {
	ID         string `gorm:"column:id"`
	KeyID      string `gorm:"column:secret_key_id"`
	Ciphertext []byte `gorm:"column:secret_ciphertext"`
}

// RotateNetworkSecrets re-encrypts every network credential while the daemon
// is stopped. The new key is written to a separate exclusive path before the
// database commit so a crash can never leave ciphertext without its key.
func RotateNetworkSecrets(ctx context.Context, databasePath, currentKeyPath, newKeyPath string) (newKeyID string, resultErr error) {
	if filepath.Clean(currentKeyPath) == filepath.Clean(newKeyPath) {
		return "", fmt.Errorf("new secret key path must differ from the current key path")
	}
	if _, err := os.Lstat(newKeyPath); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			return "", fmt.Errorf("new secret key path already exists")
		}
		return "", err
	}
	lock, err := processlock.Acquire(databasePath)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	info, err := os.Lstat(databasePath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("database must be a private regular file")
	}
	currentKey, err := security.LoadMasterKey(currentKeyPath)
	if err != nil {
		return "", err
	}
	currentStore, err := security.NewSecretStore(currentKey)
	if err != nil {
		return "", err
	}
	newKey, err := security.LoadOrCreateMasterKey(newKeyPath)
	if err != nil {
		return "", err
	}
	defer func() {
		if resultErr != nil {
			_ = os.Remove(newKeyPath)
		}
	}()
	newStore, err := security.NewSecretStore(newKey)
	if err != nil {
		return "", err
	}
	database, err := openDatabase(ctx, databasePath, false)
	if err != nil {
		return "", err
	}
	defer closeDatabase(database)
	if err := checkDatabase(database); err != nil {
		return "", err
	}
	version, err := store.SchemaVersion(database)
	if err != nil {
		return "", err
	}
	if version != store.CurrentSchemaVersion {
		return "", fmt.Errorf("secret rotation requires schema %d; got %d", store.CurrentSchemaVersion, version)
	}
	if err := database.Transaction(func(tx *gorm.DB) error {
		for _, target := range []struct {
			table, purpose string
		}{{"wireguard_tunnels", "wireguard:"}, {"uplinks", "pppoe:"}} {
			var rows []encryptedSecretRow
			if err := tx.Raw("SELECT id, secret_key_id, secret_ciphertext FROM " + target.table + " WHERE secret_key_id <> '' ORDER BY id").Scan(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				plain, err := currentStore.Open(target.purpose+row.ID, domain.EncryptedSecret{KeyID: row.KeyID, Ciphertext: row.Ciphertext})
				if err != nil {
					return fmt.Errorf("decrypt %s %s: %w", target.table, row.ID, err)
				}
				envelope, err := newStore.Seal(target.purpose+row.ID, plain)
				if err != nil {
					return err
				}
				update := tx.Table(target.table).Where("id = ? AND secret_key_id = ?", row.ID, row.KeyID).Updates(map[string]any{"secret_key_id": envelope.KeyID, "secret_ciphertext": envelope.Ciphertext})
				if update.Error != nil {
					return update.Error
				}
				if update.RowsAffected != 1 {
					return fmt.Errorf("secret %s changed concurrently", row.ID)
				}
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	if err := syncPath(databasePath); err != nil {
		return "", err
	}
	if err := syncPath(newKeyPath); err != nil {
		return "", err
	}
	return newStore.KeyID(), nil
}
