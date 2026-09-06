package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

type managementSessionRecord struct {
	ID                string `gorm:"column:id;primaryKey"`
	AccountID         int    `gorm:"column:account_id;not null"`
	TokenHash         string `gorm:"column:token_hash;not null;unique"`
	CSRFHash          string `gorm:"column:csrf_hash;not null"`
	Actor             string `gorm:"column:actor;not null"`
	Source            string `gorm:"column:source;not null"`
	CreatedAt         string `gorm:"column:created_at;not null"`
	LastSeenAt        string `gorm:"column:last_seen_at;not null"`
	ExpiresAt         string `gorm:"column:expires_at;not null"`
	AbsoluteExpiresAt string `gorm:"column:absolute_expires_at;not null"`
}

func (managementSessionRecord) TableName() string { return "management_sessions" }

func (r *SQLiteRepository) CreateManagementSession(ctx context.Context, session domain.ManagementSession) error {
	return r.db.WithContext(ctx).Create(&managementSessionRecord{
		ID: session.ID, AccountID: session.AccountID, TokenHash: session.TokenHash, CSRFHash: session.CSRFHash,
		Actor: session.Actor, Source: session.Source, CreatedAt: session.CreatedAt.UTC().Format(time.RFC3339Nano),
		LastSeenAt: session.LastSeenAt.UTC().Format(time.RFC3339Nano), ExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339Nano),
		AbsoluteExpiresAt: session.AbsoluteExpiresAt.UTC().Format(time.RFC3339Nano),
	}).Error
}

func (r *SQLiteRepository) ManagementSessionByTokenHash(ctx context.Context, tokenHash string) (domain.ManagementSession, error) {
	var record managementSessionRecord
	err := r.db.WithContext(ctx).Where("token_hash = ?", tokenHash).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ManagementSession{}, ErrNotFound
	}
	if err != nil {
		return domain.ManagementSession{}, err
	}
	return record.toDomain()
}

func (r *SQLiteRepository) RefreshManagementSession(ctx context.Context, id string, now, expiresAt time.Time) (domain.ManagementSession, error) {
	var result domain.ManagementSession
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record managementSessionRecord
		if err := tx.Where("id = ?", id).Take(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		session, err := record.toDomain()
		if err != nil {
			return err
		}
		if !session.ExpiresAt.After(now.UTC()) || !session.AbsoluteExpiresAt.After(now.UTC()) {
			return ErrNotFound
		}
		if expiresAt.After(session.AbsoluteExpiresAt) {
			expiresAt = session.AbsoluteExpiresAt
		}
		if err := tx.Model(&managementSessionRecord{}).Where("id = ?", id).Updates(map[string]any{
			"last_seen_at": now.UTC().Format(time.RFC3339Nano),
			"expires_at":   expiresAt.UTC().Format(time.RFC3339Nano),
		}).Error; err != nil {
			return err
		}
		session.LastSeenAt = now.UTC()
		session.ExpiresAt = expiresAt.UTC()
		result = session
		return nil
	})
	return result, err
}

func (r *SQLiteRepository) DeleteManagementSession(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&managementSessionRecord{}).Error
}

func (r *SQLiteRepository) ManagementSessionActive(ctx context.Context, id string, now time.Time) (bool, error) {
	var record managementSessionRecord
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	session, err := record.toDomain()
	if err != nil {
		return false, err
	}
	return session.ExpiresAt.After(now.UTC()) && session.AbsoluteExpiresAt.After(now.UTC()), nil
}

func (r managementSessionRecord) toDomain() (domain.ManagementSession, error) {
	createdAt, err := parseTime(r.CreatedAt)
	if err != nil {
		return domain.ManagementSession{}, err
	}
	lastSeenAt, err := parseTime(r.LastSeenAt)
	if err != nil {
		return domain.ManagementSession{}, err
	}
	expiresAt, err := parseTime(r.ExpiresAt)
	if err != nil {
		return domain.ManagementSession{}, err
	}
	absoluteExpiresAt, err := parseTime(r.AbsoluteExpiresAt)
	if err != nil {
		return domain.ManagementSession{}, err
	}
	return domain.ManagementSession{ID: r.ID, AccountID: r.AccountID, TokenHash: r.TokenHash, CSRFHash: r.CSRFHash,
		Actor: r.Actor, Source: r.Source, CreatedAt: createdAt, LastSeenAt: lastSeenAt,
		ExpiresAt: expiresAt, AbsoluteExpiresAt: absoluteExpiresAt}, nil
}
