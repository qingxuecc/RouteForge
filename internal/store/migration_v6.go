package store

import (
	"encoding/json"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

// migrateV6 adds explicit uplinks. Existing WAN interfaces are imported as
// Ethernet uplinks without changing their active configuration.
func migrateV6(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE IF NOT EXISTS uplinks (
		id TEXT PRIMARY KEY, type TEXT NOT NULL CHECK(type IN ('ethernet', 'pppoe')),
		interface_id TEXT NOT NULL, content TEXT NOT NULL,
		secret_key_id TEXT NOT NULL DEFAULT '', secret_ciphertext BLOB NOT NULL DEFAULT X''
	)`).Error; err != nil {
		return err
	}
	var interfaces []managedInterfaceRecord
	if err := tx.Where("purpose = ?", domain.PurposeWAN).Order("id").Find(&interfaces).Error; err != nil {
		return err
	}
	for _, record := range interfaces {
		uplink := domain.Uplink{ID: "wan-" + record.ID, Name: record.DisplayName, Type: domain.UplinkEthernet, InterfaceID: record.ID, MTU: record.MTU, MRU: record.MTU, UsePeerDNS: true, Enabled: true, HealthTarget: "1.1.1.1"}
		raw, err := json.Marshal(uplink)
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT OR IGNORE INTO uplinks(id,type,interface_id,content) VALUES(?,?,?,?)`, uplink.ID, uplink.Type, uplink.InterfaceID, string(raw)).Error; err != nil {
			return err
		}
	}
	return nil
}
