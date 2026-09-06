package store

import "gorm.io/gorm"

func migrateV8(tx *gorm.DB) error {
	return tx.Exec(`CREATE TABLE IF NOT EXISTS qos_policies (
		id TEXT PRIMARY KEY, uplink_id TEXT NOT NULL UNIQUE, content TEXT NOT NULL
	)`).Error
}
