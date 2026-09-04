package store

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"routeforge/internal/domain"
)

func (r *SQLiteRepository) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS config_state (id INTEGER PRIMARY KEY CHECK(id = 1), generation INTEGER NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS managed_interfaces (
			id TEXT PRIMARY KEY, display_name TEXT NOT NULL, permanent_mac TEXT NOT NULL UNIQUE,
			purpose TEXT NOT NULL, ipv4_method TEXT NOT NULL, ipv4_cidr TEXT NOT NULL DEFAULT '',
			ipv4_gateway TEXT NOT NULL DEFAULT '', ipv4_dns TEXT NOT NULL DEFAULT '[]',
			default_route INTEGER NOT NULL, mtu INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS network_settings (id INTEGER PRIMARY KEY CHECK(id = 1), content TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS port_forwards (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, wan_interface_id TEXT NOT NULL,
			protocol TEXT NOT NULL CHECK(protocol IN ('tcp', 'udp')),
			external_port INTEGER NOT NULL CHECK(external_port BETWEEN 1 AND 65535),
			target_zone TEXT NOT NULL CHECK(target_zone IN ('lan', 'docker')),
			target_ip TEXT NOT NULL, target_port INTEGER NOT NULL CHECK(target_port BETWEEN 1 AND 65535),
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
			UNIQUE(wan_interface_id, protocol, external_port)
		);`,
		`CREATE TABLE IF NOT EXISTS changesets (
			id TEXT PRIMARY KEY, base_generation INTEGER NOT NULL, state TEXT NOT NULL,
			plan TEXT NOT NULL, config TEXT NOT NULL, warnings_acknowledged INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL,
			confirmation_deadline TEXT, failure TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS changesets_state_created ON changesets(state, created_at DESC);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS changesets_single_active ON changesets((1)) WHERE state IN ('applying', 'pending_confirmation', 'rolling_back');`,
		`CREATE TABLE IF NOT EXISTS snapshots (
			changeset_id TEXT NOT NULL, position INTEGER NOT NULL, participant TEXT NOT NULL,
			content TEXT NOT NULL, created_at TEXT NOT NULL,
			PRIMARY KEY(changeset_id, position), UNIQUE(changeset_id, participant),
			FOREIGN KEY(changeset_id) REFERENCES changesets(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS management_sessions (
			id TEXT PRIMARY KEY, token_hash TEXT NOT NULL UNIQUE, csrf_hash TEXT NOT NULL,
			actor TEXT NOT NULL, source TEXT NOT NULL, created_at TEXT NOT NULL,
			last_seen_at TEXT NOT NULL, expires_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS management_sessions_expires ON management_sessions(expires_at);`,
		`CREATE TABLE IF NOT EXISTS audit_events (
			id TEXT PRIMARY KEY, created_at TEXT NOT NULL, actor TEXT NOT NULL, source TEXT NOT NULL,
			request_id TEXT NOT NULL, action TEXT NOT NULL, object_type TEXT NOT NULL, object_id TEXT NOT NULL,
			changeset_id TEXT NOT NULL DEFAULT '', before_generation INTEGER, after_generation INTEGER,
			result TEXT NOT NULL, details TEXT NOT NULL DEFAULT '{}'
		);`,
		`CREATE INDEX IF NOT EXISTS audit_events_created ON audit_events(created_at DESC, id DESC);`,
	}
	defaultSettings, err := json.Marshal(domain.DefaultNetworkSettings())
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		if !tx.Migrator().HasColumn(&changeSetRecord{}, "WarningsAcknowledged") {
			if err := tx.Exec(`ALTER TABLE changesets ADD COLUMN warnings_acknowledged INTEGER NOT NULL DEFAULT 0`).Error; err != nil {
				return err
			}
		}
		if !tx.Migrator().HasColumn(&changeSetRecord{}, "Actor") {
			if err := tx.Exec(`ALTER TABLE changesets ADD COLUMN actor TEXT NOT NULL DEFAULT 'system'`).Error; err != nil {
				return err
			}
		}
		if !tx.Migrator().HasColumn(&changeSetRecord{}, "SessionID") {
			if err := tx.Exec(`ALTER TABLE changesets ADD COLUMN session_id TEXT NOT NULL DEFAULT ''`).Error; err != nil {
				return err
			}
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&configStateRecord{ID: 1, Generation: 0}).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&networkSettingsRecord{ID: 1, Content: string(defaultSettings)}).Error
	})
}
