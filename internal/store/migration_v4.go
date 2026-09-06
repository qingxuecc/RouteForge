package store

import "gorm.io/gorm"

func migrateV4(tx *gorm.DB) error {
	return tx.Exec(`CREATE TABLE IF NOT EXISTS wireguard_tunnels (
		id TEXT PRIMARY KEY, interface_name TEXT NOT NULL UNIQUE,
		listen_port INTEGER NOT NULL UNIQUE CHECK(listen_port BETWEEN 1 AND 65535),
		content TEXT NOT NULL, secret_key_id TEXT NOT NULL, secret_ciphertext BLOB NOT NULL
	)`).Error
}
