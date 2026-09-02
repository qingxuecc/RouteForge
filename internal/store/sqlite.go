package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	"routeforge/internal/domain"
)

var ErrGenerationConflict = errors.New("generation conflict")
var ErrNotFound = errors.New("not found")

type SQLiteRepository struct{ db *sql.DB }

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository { return &SQLiteRepository{db: db} }

func (r *SQLiteRepository) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS config_state (id INTEGER PRIMARY KEY CHECK(id = 1), generation INTEGER NOT NULL);`,
		`INSERT OR IGNORE INTO config_state(id, generation) VALUES(1, 0);`,
		`CREATE TABLE IF NOT EXISTS managed_interfaces (
			id TEXT PRIMARY KEY, display_name TEXT NOT NULL, permanent_mac TEXT NOT NULL UNIQUE,
			purpose TEXT NOT NULL, ipv4_method TEXT NOT NULL, ipv4_cidr TEXT NOT NULL DEFAULT '',
			ipv4_gateway TEXT NOT NULL DEFAULT '', ipv4_dns TEXT NOT NULL DEFAULT '[]',
			default_route INTEGER NOT NULL, mtu INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS network_settings (id INTEGER PRIMARY KEY CHECK(id = 1), content TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS changesets (
			id TEXT PRIMARY KEY, base_generation INTEGER NOT NULL, state TEXT NOT NULL,
			plan TEXT NOT NULL, config TEXT NOT NULL, created_at TEXT NOT NULL,
			confirmation_deadline TEXT, failure TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS changesets_state_created ON changesets(state, created_at DESC);`,
	}
	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	defaultSettings, err := json.Marshal(domain.DefaultNetworkSettings())
	if err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `INSERT OR IGNORE INTO network_settings(id, content) VALUES(1, ?)`, string(defaultSettings)); err != nil {
		return err
	}
	return nil
}

func (r *SQLiteRepository) CreateChangeSet(ctx context.Context, item domain.ChangeSet) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO changesets(id, base_generation, state, plan, config, created_at, confirmation_deadline, failure) VALUES(?,?,?,?,?,?,?,?)`, item.ID, item.BaseGeneration, item.State, string(item.Plan), string(item.Config), item.CreatedAt.UTC().Format(time.RFC3339Nano), nullableTime(item.ConfirmationDeadline), item.Failure)
	return err
}

func (r *SQLiteRepository) ChangeSet(ctx context.Context, id string) (domain.ChangeSet, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, base_generation, state, plan, config, created_at, confirmation_deadline, failure FROM changesets WHERE id = ?`, id)
	return scanChangeSet(row)
}

func (r *SQLiteRepository) LatestActiveChangeSet(ctx context.Context) (*domain.ChangeSet, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, base_generation, state, plan, config, created_at, confirmation_deadline, failure FROM changesets WHERE state IN ('applying', 'pending_confirmation', 'rolling_back') ORDER BY created_at DESC LIMIT 1`)
	item, err := scanChangeSet(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func scanChangeSet(row scanner) (domain.ChangeSet, error) {
	var item domain.ChangeSet
	var state, created string
	var deadline sql.NullString
	err := row.Scan(&item.ID, &item.BaseGeneration, &state, &item.Plan, &item.Config, &created, &deadline, &item.Failure)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	item.State = domain.ChangeSetState(state)
	item.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return item, err
	}
	if deadline.Valid {
		value, err := time.Parse(time.RFC3339Nano, deadline.String)
		if err != nil {
			return item, err
		}
		item.ConfirmationDeadline = &value
	}
	return item, nil
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func (r *SQLiteRepository) Snapshot(ctx context.Context) (domain.ConfigSnapshot, error) {
	generation, err := r.generation(ctx, r.db)
	if err != nil {
		return domain.ConfigSnapshot{}, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, display_name, permanent_mac, purpose, ipv4_method, ipv4_cidr, ipv4_gateway, ipv4_dns, default_route, mtu, created_at, updated_at FROM managed_interfaces ORDER BY display_name`)
	if err != nil {
		return domain.ConfigSnapshot{}, err
	}
	defer rows.Close()
	settings, err := r.NetworkSettings(ctx)
	if err != nil {
		return domain.ConfigSnapshot{}, err
	}
	result := domain.ConfigSnapshot{Generation: generation, LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding}
	for rows.Next() {
		item, err := scanManaged(rows)
		if err != nil {
			return domain.ConfigSnapshot{}, err
		}
		result.Interfaces = append(result.Interfaces, item)
	}
	return result, rows.Err()
}

func (r *SQLiteRepository) NetworkSettings(ctx context.Context) (domain.NetworkSettings, error) {
	var raw string
	if err := r.db.QueryRowContext(ctx, `SELECT content FROM network_settings WHERE id = 1`).Scan(&raw); err != nil {
		return domain.NetworkSettings{}, err
	}
	var settings domain.NetworkSettings
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return domain.NetworkSettings{}, fmt.Errorf("decode network settings: %w", err)
	}
	return settings, nil
}

func (r *SQLiteRepository) UpdateNetworkSettings(ctx context.Context, expectedGeneration int64, settings domain.NetworkSettings) (int64, error) {
	raw, err := json.Marshal(settings)
	if err != nil {
		return 0, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := r.requireGeneration(ctx, tx, expectedGeneration); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE network_settings SET content = ? WHERE id = 1`, string(raw)); err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	if _, err := tx.ExecContext(ctx, `UPDATE config_state SET generation = ? WHERE id = 1`, next); err != nil {
		return 0, err
	}
	return next, tx.Commit()
}

func (r *SQLiteRepository) Create(ctx context.Context, expectedGeneration int64, item domain.ManagedInterface) (int64, error) {
	dns, err := json.Marshal(item.IPv4.DNS)
	if err != nil {
		return 0, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := r.requireGeneration(ctx, tx, expectedGeneration); err != nil {
		return 0, err
	}
	if item.Purpose == domain.PurposeWAN {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM managed_interfaces WHERE purpose = 'wan'`).Scan(&count); err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, fmt.Errorf("a WAN interface is already configured")
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO managed_interfaces(id, display_name, permanent_mac, purpose, ipv4_method, ipv4_cidr, ipv4_gateway, ipv4_dns, default_route, mtu, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, item.ID, item.DisplayName, strings.ToLower(item.PermanentMAC), item.Purpose, item.IPv4.Method, item.IPv4.CIDR, item.IPv4.Gateway, string(dns), boolToInt(item.DefaultRoute), item.MTU, item.CreatedAt.UTC().Format(time.RFC3339Nano), item.UpdatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	if _, err = tx.ExecContext(ctx, `UPDATE config_state SET generation = ? WHERE id = 1`, next); err != nil {
		return 0, err
	}
	return next, tx.Commit()
}

func (r *SQLiteRepository) Delete(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := r.requireGeneration(ctx, tx, expectedGeneration); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM managed_interfaces WHERE id = ?`, id)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, ErrNotFound
	}
	next := expectedGeneration + 1
	if _, err = tx.ExecContext(ctx, `UPDATE config_state SET generation = ? WHERE id = 1`, next); err != nil {
		return 0, err
	}
	return next, tx.Commit()
}

func (r *SQLiteRepository) generation(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int64, error) {
	var generation int64
	err := queryer.QueryRowContext(ctx, `SELECT generation FROM config_state WHERE id = 1`).Scan(&generation)
	return generation, err
}

func (r *SQLiteRepository) requireGeneration(ctx context.Context, tx *sql.Tx, expected int64) error {
	actual, err := r.generation(ctx, tx)
	if err != nil {
		return err
	}
	if actual != expected {
		return ErrGenerationConflict
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanManaged(row scanner) (domain.ManagedInterface, error) {
	var item domain.ManagedInterface
	var purpose, method, created, updated, dns string
	var defaultRoute int
	err := row.Scan(&item.ID, &item.DisplayName, &item.PermanentMAC, &purpose, &method, &item.IPv4.CIDR, &item.IPv4.Gateway, &dns, &defaultRoute, &item.MTU, &created, &updated)
	if err != nil {
		return item, err
	}
	item.Purpose = domain.InterfacePurpose(purpose)
	item.IPv4.Method = domain.IPv4Method(method)
	if err := json.Unmarshal([]byte(dns), &item.IPv4.DNS); err != nil {
		return item, err
	}
	item.DefaultRoute = defaultRoute == 1
	item.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return item, err
	}
	item.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	return item, err
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
