package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	gormsqlite "github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"routeforge/internal/domain"
)

var ErrGenerationConflict = errors.New("generation conflict")
var ErrNotFound = errors.New("not found")
var ErrChangeSetStateConflict = errors.New("changeset state conflict")
var ErrActiveChangeSet = errors.New("another changeset is active")
var ErrConfirmationExpired = errors.New("changeset confirmation deadline expired")

var activeChangeSetStates = []string{
	string(domain.ChangeSetApplying),
	string(domain.ChangeSetPendingConfirmation),
	string(domain.ChangeSetRollingBack),
}

type SQLiteRepository struct{ db *gorm.DB }

// OpenSQLite creates the project's GORM connection with a pure-Go SQLite
// dialect. Serializing the connection is intentional: configuration writes
// are short transactions and must not race around the generation guard.
func OpenSQLite(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(gormsqlite.Open(withSQLitePragmas(dsn)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db, nil
}

func withSQLitePragmas(dsn string) string {
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
}

func NewSQLiteRepository(db *gorm.DB) *SQLiteRepository { return &SQLiteRepository{db: db} }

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
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&configStateRecord{ID: 1, Generation: 0}).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&networkSettingsRecord{ID: 1, Content: string(defaultSettings)}).Error
	})
}

func (r *SQLiteRepository) CreateChangeSet(ctx context.Context, item domain.ChangeSet) error {
	record := changeSetRecordFromDomain(item)
	return r.db.WithContext(ctx).Create(&record).Error
}

// ClaimChangeSetForApply atomically enforces the base generation and the
// single-active-ChangeSet rule before moving a validated record to applying.
func (r *SQLiteRepository) ClaimChangeSetForApply(ctx context.Context, id string) (domain.ChangeSet, error) {
	var result domain.ChangeSet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record, err := findChangeSet(tx, id)
		if err != nil {
			return err
		}
		if domain.ChangeSetState(record.State) != domain.ChangeSetValidated {
			return ErrChangeSetStateConflict
		}
		generation, err := currentGeneration(tx)
		if err != nil {
			return err
		}
		if generation != record.BaseGeneration {
			return ErrGenerationConflict
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		update := tx.Model(&changeSetRecord{}).
			Where("id = ? AND state = ?", id, domain.ChangeSetValidated).
			Update("state", domain.ChangeSetApplying)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrChangeSetStateConflict
		}
		record.State = string(domain.ChangeSetApplying)
		result, err = record.toDomain()
		return err
	})
	return result, err
}

func (r *SQLiteRepository) TransitionChangeSet(ctx context.Context, id string, from, to domain.ChangeSetState, deadline *time.Time, failure string) (domain.ChangeSet, error) {
	if !from.CanTransitionTo(to) {
		return domain.ChangeSet{}, fmt.Errorf("%w: %s cannot transition to %s", ErrChangeSetStateConflict, from, to)
	}
	var result domain.ChangeSet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record, err := findChangeSet(tx, id)
		if err != nil {
			return err
		}
		if domain.ChangeSetState(record.State) != from {
			return ErrChangeSetStateConflict
		}
		update := tx.Model(&changeSetRecord{}).
			Where("id = ? AND state = ?", id, from).
			Updates(map[string]any{
				"state":                 to,
				"confirmation_deadline": formatNullableTime(deadline),
				"failure":               failure,
			})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrChangeSetStateConflict
		}
		record.State = string(to)
		record.ConfirmationDeadline = formatNullableTime(deadline)
		record.Failure = failure
		result, err = record.toDomain()
		return err
	})
	return result, err
}

func (r *SQLiteRepository) ConfirmChangeSet(ctx context.Context, id string, now time.Time) (domain.ChangeSet, error) {
	var result domain.ChangeSet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record, err := findChangeSet(tx, id)
		if err != nil {
			return err
		}
		item, err := record.toDomain()
		if err != nil {
			return err
		}
		if item.State != domain.ChangeSetPendingConfirmation {
			return ErrChangeSetStateConflict
		}
		if item.ConfirmationDeadline == nil || !item.ConfirmationDeadline.After(now.UTC()) {
			return ErrConfirmationExpired
		}
		update := tx.Model(&changeSetRecord{}).
			Where("id = ? AND state = ?", id, domain.ChangeSetPendingConfirmation).
			Updates(map[string]any{"state": domain.ChangeSetConfirmed, "confirmation_deadline": nil, "failure": ""})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrChangeSetStateConflict
		}
		item.State = domain.ChangeSetConfirmed
		item.ConfirmationDeadline = nil
		item.Failure = ""
		result = item
		return nil
	})
	return result, err
}

func (r *SQLiteRepository) SaveChangeSetSnapshots(ctx context.Context, id string, snapshots []domain.ChangeSetSnapshot) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record, err := findChangeSet(tx, id)
		if err != nil {
			return err
		}
		if domain.ChangeSetState(record.State) != domain.ChangeSetApplying {
			return ErrChangeSetStateConflict
		}
		if err := tx.Where("changeset_id = ?", id).Delete(&snapshotRecord{}).Error; err != nil {
			return err
		}
		rows := make([]snapshotRecord, 0, len(snapshots))
		for position, snapshot := range snapshots {
			createdAt := snapshot.CreatedAt
			if createdAt.IsZero() {
				createdAt = time.Now().UTC()
			}
			rows = append(rows, snapshotRecord{
				ChangeSetID: id,
				Position:    position,
				Participant: snapshot.Participant,
				Content:     string(snapshot.Content),
				CreatedAt:   createdAt.UTC().Format(time.RFC3339Nano),
			})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

func (r *SQLiteRepository) ChangeSetSnapshots(ctx context.Context, id string) ([]domain.ChangeSetSnapshot, error) {
	var records []snapshotRecord
	if err := r.db.WithContext(ctx).Where("changeset_id = ?", id).Order("position").Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.ChangeSetSnapshot, 0, len(records))
	for _, record := range records {
		item, err := record.toDomain()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *SQLiteRepository) ChangeSet(ctx context.Context, id string) (domain.ChangeSet, error) {
	record, err := findChangeSet(r.db.WithContext(ctx), id)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	return record.toDomain()
}

func (r *SQLiteRepository) LatestActiveChangeSet(ctx context.Context) (*domain.ChangeSet, error) {
	var record changeSetRecord
	err := r.db.WithContext(ctx).
		Where("state IN ?", activeChangeSetStates).
		Order("created_at DESC").
		Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item, err := record.toDomain()
	return &item, err
}

func (r *SQLiteRepository) PendingConfirmationChangeSets(ctx context.Context) ([]domain.ChangeSet, error) {
	var records []changeSetRecord
	if err := r.db.WithContext(ctx).
		Where("state = ?", domain.ChangeSetPendingConfirmation).
		Order("created_at").
		Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]domain.ChangeSet, 0, len(records))
	for _, record := range records {
		item, err := record.toDomain()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *SQLiteRepository) Snapshot(ctx context.Context) (domain.ConfigSnapshot, error) {
	var result domain.ConfigSnapshot
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		generation, err := currentGeneration(tx)
		if err != nil {
			return err
		}
		settings, err := readNetworkSettings(tx)
		if err != nil {
			return err
		}
		var records []managedInterfaceRecord
		if err := tx.Order("display_name").Find(&records).Error; err != nil {
			return err
		}
		result = domain.ConfigSnapshot{
			Generation: generation,
			LAN:        settings.LAN,
			DHCP:       settings.DHCP,
			Forwarding: settings.Forwarding,
			Interfaces: make([]domain.ManagedInterface, 0, len(records)),
		}
		for _, record := range records {
			item, err := record.toDomain()
			if err != nil {
				return err
			}
			result.Interfaces = append(result.Interfaces, item)
		}
		return nil
	})
	return result, err
}

func (r *SQLiteRepository) NetworkSettings(ctx context.Context) (domain.NetworkSettings, error) {
	return readNetworkSettings(r.db.WithContext(ctx))
}

func (r *SQLiteRepository) UpdateNetworkSettings(ctx context.Context, expectedGeneration int64, settings domain.NetworkSettings) (int64, error) {
	raw, err := json.Marshal(settings)
	if err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		update := tx.Model(&networkSettingsRecord{}).Where("id = ?", 1).Update("content", string(raw))
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrNotFound
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) Create(ctx context.Context, expectedGeneration int64, item domain.ManagedInterface) (int64, error) {
	record, err := managedInterfaceRecordFromDomain(item)
	if err != nil {
		return 0, err
	}
	next := expectedGeneration + 1
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		if item.Purpose == domain.PurposeWAN {
			var count int64
			if err := tx.Model(&managedInterfaceRecord{}).Where("purpose = ?", domain.PurposeWAN).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return fmt.Errorf("a WAN interface is already configured")
			}
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func (r *SQLiteRepository) Delete(ctx context.Context, expectedGeneration int64, id string) (int64, error) {
	next := expectedGeneration + 1
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireGeneration(tx, expectedGeneration); err != nil {
			return err
		}
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Where("id = ?", id).Delete(&managedInterfaceRecord{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Model(&configStateRecord{}).Where("id = ?", 1).Update("generation", next).Error
	})
	return next, err
}

func findChangeSet(db *gorm.DB, id string) (changeSetRecord, error) {
	var record changeSetRecord
	err := db.Where("id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record, ErrNotFound
	}
	return record, err
}

func currentGeneration(db *gorm.DB) (int64, error) {
	var state configStateRecord
	if err := db.Where("id = ?", 1).Take(&state).Error; err != nil {
		return 0, err
	}
	return state.Generation, nil
}

func requireGeneration(db *gorm.DB, expected int64) error {
	actual, err := currentGeneration(db)
	if err != nil {
		return err
	}
	if actual != expected {
		return ErrGenerationConflict
	}
	return nil
}

func requireNoActiveChangeSet(db *gorm.DB) error {
	var active int64
	if err := db.Model(&changeSetRecord{}).Where("state IN ?", activeChangeSetStates).Count(&active).Error; err != nil {
		return err
	}
	if active > 0 {
		return ErrActiveChangeSet
	}
	return nil
}

func readNetworkSettings(db *gorm.DB) (domain.NetworkSettings, error) {
	var record networkSettingsRecord
	if err := db.Where("id = ?", 1).Take(&record).Error; err != nil {
		return domain.NetworkSettings{}, err
	}
	var settings domain.NetworkSettings
	if err := json.Unmarshal([]byte(record.Content), &settings); err != nil {
		return domain.NetworkSettings{}, fmt.Errorf("decode network settings: %w", err)
	}
	return settings, nil
}

func formatNullableTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

type configStateRecord struct {
	ID         int   `gorm:"column:id;primaryKey"`
	Generation int64 `gorm:"column:generation;not null"`
}

func (configStateRecord) TableName() string { return "config_state" }

type networkSettingsRecord struct {
	ID      int    `gorm:"column:id;primaryKey"`
	Content string `gorm:"column:content;not null"`
}

func (networkSettingsRecord) TableName() string { return "network_settings" }

type managedInterfaceRecord struct {
	ID            string `gorm:"column:id;primaryKey"`
	DisplayName   string `gorm:"column:display_name;not null"`
	PermanentMAC  string `gorm:"column:permanent_mac;not null;unique"`
	Purpose       string `gorm:"column:purpose;not null"`
	IPv4Method    string `gorm:"column:ipv4_method;not null"`
	IPv4CIDR      string `gorm:"column:ipv4_cidr;not null"`
	IPv4Gateway   string `gorm:"column:ipv4_gateway;not null"`
	IPv4DNS       string `gorm:"column:ipv4_dns;not null"`
	DefaultRoute  bool   `gorm:"column:default_route;not null"`
	MTU           int    `gorm:"column:mtu;not null"`
	CreatedAtText string `gorm:"column:created_at;not null"`
	UpdatedAtText string `gorm:"column:updated_at;not null"`
}

func (managedInterfaceRecord) TableName() string { return "managed_interfaces" }

func managedInterfaceRecordFromDomain(item domain.ManagedInterface) (managedInterfaceRecord, error) {
	dns, err := json.Marshal(item.IPv4.DNS)
	if err != nil {
		return managedInterfaceRecord{}, err
	}
	return managedInterfaceRecord{
		ID:            item.ID,
		DisplayName:   item.DisplayName,
		PermanentMAC:  strings.ToLower(item.PermanentMAC),
		Purpose:       string(item.Purpose),
		IPv4Method:    string(item.IPv4.Method),
		IPv4CIDR:      item.IPv4.CIDR,
		IPv4Gateway:   item.IPv4.Gateway,
		IPv4DNS:       string(dns),
		DefaultRoute:  item.DefaultRoute,
		MTU:           item.MTU,
		CreatedAtText: item.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAtText: item.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}, nil
}

func (r managedInterfaceRecord) toDomain() (domain.ManagedInterface, error) {
	item := domain.ManagedInterface{
		ID:           r.ID,
		DisplayName:  r.DisplayName,
		PermanentMAC: r.PermanentMAC,
		Purpose:      domain.InterfacePurpose(r.Purpose),
		IPv4: domain.IPv4Config{
			Method:  domain.IPv4Method(r.IPv4Method),
			CIDR:    r.IPv4CIDR,
			Gateway: r.IPv4Gateway,
		},
		DefaultRoute: r.DefaultRoute,
		MTU:          r.MTU,
	}
	if err := json.Unmarshal([]byte(r.IPv4DNS), &item.IPv4.DNS); err != nil {
		return item, err
	}
	createdAt, err := parseTime(r.CreatedAtText)
	if err != nil {
		return item, err
	}
	updatedAt, err := parseTime(r.UpdatedAtText)
	if err != nil {
		return item, err
	}
	item.CreatedAt = createdAt
	item.UpdatedAt = updatedAt
	return item, nil
}

type changeSetRecord struct {
	ID                   string  `gorm:"column:id;primaryKey"`
	BaseGeneration       int64   `gorm:"column:base_generation;not null"`
	State                string  `gorm:"column:state;not null"`
	Plan                 string  `gorm:"column:plan;not null"`
	Config               string  `gorm:"column:config;not null"`
	WarningsAcknowledged bool    `gorm:"column:warnings_acknowledged;not null;default:false"`
	CreatedAtText        string  `gorm:"column:created_at;not null"`
	ConfirmationDeadline *string `gorm:"column:confirmation_deadline"`
	Failure              string  `gorm:"column:failure;not null"`
}

func (changeSetRecord) TableName() string { return "changesets" }

func changeSetRecordFromDomain(item domain.ChangeSet) changeSetRecord {
	return changeSetRecord{
		ID:                   item.ID,
		BaseGeneration:       item.BaseGeneration,
		State:                string(item.State),
		Plan:                 string(item.Plan),
		Config:               string(item.Config),
		WarningsAcknowledged: item.WarningsAcknowledged,
		CreatedAtText:        item.CreatedAt.UTC().Format(time.RFC3339Nano),
		ConfirmationDeadline: formatNullableTime(item.ConfirmationDeadline),
		Failure:              item.Failure,
	}
}

func (r changeSetRecord) toDomain() (domain.ChangeSet, error) {
	createdAt, err := parseTime(r.CreatedAtText)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	item := domain.ChangeSet{
		ID:                   r.ID,
		BaseGeneration:       r.BaseGeneration,
		State:                domain.ChangeSetState(r.State),
		Plan:                 json.RawMessage(r.Plan),
		Config:               json.RawMessage(r.Config),
		WarningsAcknowledged: r.WarningsAcknowledged,
		CreatedAt:            createdAt,
		Failure:              r.Failure,
	}
	if r.ConfirmationDeadline != nil {
		deadline, err := parseTime(*r.ConfirmationDeadline)
		if err != nil {
			return domain.ChangeSet{}, err
		}
		item.ConfirmationDeadline = &deadline
	}
	return item, nil
}

type snapshotRecord struct {
	ChangeSetID string `gorm:"column:changeset_id;primaryKey"`
	Position    int    `gorm:"column:position;primaryKey"`
	Participant string `gorm:"column:participant;not null"`
	Content     string `gorm:"column:content;not null"`
	CreatedAt   string `gorm:"column:created_at;not null"`
}

func (snapshotRecord) TableName() string { return "snapshots" }

func (r snapshotRecord) toDomain() (domain.ChangeSetSnapshot, error) {
	createdAt, err := parseTime(r.CreatedAt)
	if err != nil {
		return domain.ChangeSetSnapshot{}, err
	}
	return domain.ChangeSetSnapshot{
		ChangeSetID: r.ChangeSetID,
		Position:    r.Position,
		Participant: r.Participant,
		Content:     json.RawMessage(r.Content),
		CreatedAt:   createdAt,
	}, nil
}
