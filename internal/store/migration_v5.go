package store

import (
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"routeforge/internal/domain"
)

func migrateV5(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE IF NOT EXISTS network_ipv6 (id INTEGER PRIMARY KEY CHECK(id = 1), content TEXT NOT NULL)`).Error; err != nil {
		return err
	}
	raw, err := json.Marshal(domain.DefaultIPv6Config())
	if err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ipv6ConfigRecord{ID: 1, Content: string(raw)}).Error
}
