package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

type adminAccountRecord struct {
	ID           int    `gorm:"column:id;primaryKey"`
	Username     string `gorm:"column:username;not null;unique"`
	PasswordHash string `gorm:"column:password_hash;not null"`
	CreatedAt    string `gorm:"column:created_at;not null"`
	UpdatedAt    string `gorm:"column:updated_at;not null"`
}

func (adminAccountRecord) TableName() string { return "admin_accounts" }

func (r *SQLiteRepository) AdminAccount(ctx context.Context) (domain.AdminAccount, error) {
	var record adminAccountRecord
	err := r.db.WithContext(ctx).Where("id = 1").Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.AdminAccount{}, ErrNotFound
	}
	if err != nil {
		return domain.AdminAccount{}, err
	}
	return record.toDomain()
}

func (r *SQLiteRepository) CreateAdminAccount(ctx context.Context, account domain.AdminAccount) error {
	record := adminAccountRecord{
		ID: 1, Username: account.Username, PasswordHash: account.PasswordHash,
		CreatedAt: account.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: account.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	result := r.db.WithContext(ctx).Create(&record)
	if result.Error != nil {
		if _, err := r.AdminAccount(ctx); err == nil {
			return ErrAlreadyInitialized
		}
	}
	return result.Error
}

func (r *SQLiteRepository) ReplaceAdminPassword(ctx context.Context, accountID int, currentHash, nextHash string, updatedAt time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Model(&adminAccountRecord{}).
			Where("id = ? AND password_hash = ?", accountID, currentHash).
			Updates(map[string]any{"password_hash": nextHash, "updated_at": updatedAt.UTC().Format(time.RFC3339Nano)})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrCredentialConflict
		}
		return tx.Where("1 = 1").Delete(&managementSessionRecord{}).Error
	})
}

func (r *SQLiteRepository) ResetAdminPassword(ctx context.Context, nextHash string, updatedAt time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireNoActiveChangeSet(tx); err != nil {
			return err
		}
		result := tx.Model(&adminAccountRecord{}).Where("id = 1").Updates(map[string]any{
			"password_hash": nextHash, "updated_at": updatedAt.UTC().Format(time.RFC3339Nano),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNotFound
		}
		if err := tx.Where("1 = 1").Delete(&managementSessionRecord{}).Error; err != nil {
			return err
		}
		details, err := json.Marshal(map[string]any{"sessionsRevoked": true})
		if err != nil {
			return err
		}
		return NewSQLiteRepository(tx).CreateAuditEvent(ctx, domain.AuditEvent{
			ID: rand.Text(), CreatedAt: updatedAt.UTC(), Actor: "local-operator", Source: "maintenance",
			Action: "account.password.reset", ObjectType: "account", ObjectID: "admin", Result: "success", Details: details,
		})
	})
}

func (r adminAccountRecord) toDomain() (domain.AdminAccount, error) {
	createdAt, err := parseTime(r.CreatedAt)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	updatedAt, err := parseTime(r.UpdatedAt)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	return domain.AdminAccount{ID: r.ID, Username: r.Username, PasswordHash: r.PasswordHash, CreatedAt: createdAt, UpdatedAt: updatedAt}, nil
}
