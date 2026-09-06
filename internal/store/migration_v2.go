package store

import "gorm.io/gorm"

// migrateV2 replaces bootstrap-token authentication with a singleton local
// administrator. Existing sessions are intentionally revoked during upgrade.
func migrateV2(tx *gorm.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS admin_accounts (
			id INTEGER PRIMARY KEY CHECK(id = 1), username TEXT NOT NULL UNIQUE COLLATE NOCASE,
			password_hash TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		);`,
		`DELETE FROM management_sessions;`,
	}
	for _, statement := range statements {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	if !tx.Migrator().HasColumn(&managementSessionRecord{}, "AccountID") {
		if err := tx.Exec(`ALTER TABLE management_sessions ADD COLUMN account_id INTEGER NOT NULL DEFAULT 1`).Error; err != nil {
			return err
		}
	}
	if !tx.Migrator().HasColumn(&managementSessionRecord{}, "AbsoluteExpiresAt") {
		if err := tx.Exec(`ALTER TABLE management_sessions ADD COLUMN absolute_expires_at TEXT NOT NULL DEFAULT ''`).Error; err != nil {
			return err
		}
	}
	return tx.Exec(`CREATE INDEX IF NOT EXISTS management_sessions_account ON management_sessions(account_id)`).Error
}
