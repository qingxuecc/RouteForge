package store

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

const CurrentSchemaVersion = 9

var ErrUnsupportedSchema = errors.New("unsupported database schema; database downgrade is not supported")

// SchemaVersion is read-only. Version zero denotes the legacy unversioned schema.
func SchemaVersion(db *gorm.DB) (int, error) {
	var version int
	if err := db.Raw("PRAGMA user_version").Scan(&version).Error; err != nil {
		return 0, err
	}
	if version < 0 || version > CurrentSchemaVersion {
		return 0, fmt.Errorf("%w: got %d, maximum %d", ErrUnsupportedSchema, version, CurrentSchemaVersion)
	}
	return version, nil
}

// Migrate advances an ordered schema ledger atomically, including its version.
// Unknown future versions are refused before executing any DDL or seed writes.
func (r *SQLiteRepository) Migrate(ctx context.Context) error {
	migrations := []func(*gorm.DB) error{migrateV1, migrateV2, migrateV3, migrateV4, migrateV5, migrateV6, migrateV7, migrateV8, migrateV9}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		version, err := SchemaVersion(tx)
		if err != nil {
			return err
		}
		for version < CurrentSchemaVersion {
			if err := migrations[version](tx); err != nil {
				return fmt.Errorf("migrate schema to %d: %w", version+1, err)
			}
			version++
			if err := tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", version)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
