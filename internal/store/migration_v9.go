package store

import "gorm.io/gorm"

func migrateV9(tx *gorm.DB) error {
	return tx.Exec(`CREATE TABLE IF NOT EXISTS traffic_rules (
		id TEXT PRIMARY KEY, priority INTEGER NOT NULL, content TEXT NOT NULL
	)`).Error
}
