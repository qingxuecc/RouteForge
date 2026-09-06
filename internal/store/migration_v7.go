package store

import "gorm.io/gorm"

func migrateV7(tx *gorm.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS wan_groups (id TEXT PRIMARY KEY, content TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS routing_policies (id TEXT PRIMARY KEY, priority INTEGER NOT NULL UNIQUE, content TEXT NOT NULL);`,
	}
	for _, statement := range statements {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
