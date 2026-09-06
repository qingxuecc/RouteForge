package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

var activeChangeSetStates = []string{
	string(domain.ChangeSetApplying),
	string(domain.ChangeSetPendingConfirmation),
	string(domain.ChangeSetRollingBack),
}

func (r *SQLiteRepository) CreateChangeSet(ctx context.Context, item domain.ChangeSet) error {
	record := changeSetRecordFromDomain(item)
	return r.db.WithContext(ctx).Create(&record).Error
}

// ClaimChangeSetForApply atomically enforces the base generation and the
// single-active-ChangeSet rule before moving a validated record to applying.
func (r *SQLiteRepository) ClaimChangeSetForApply(ctx context.Context, id, actor, sessionID string) (domain.ChangeSet, error) {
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
		update := tx.Model(&changeSetRecord{}).Where("id = ? AND state = ?", id, domain.ChangeSetValidated).Updates(map[string]any{
			"state":      domain.ChangeSetApplying,
			"actor":      actor,
			"session_id": sessionID,
		})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrChangeSetStateConflict
		}
		record.State = string(domain.ChangeSetApplying)
		record.Actor = actor
		record.SessionID = sessionID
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
		update := tx.Model(&changeSetRecord{}).Where("id = ? AND state = ?", id, from).Updates(map[string]any{
			"state": to, "confirmation_deadline": formatNullableTime(deadline), "failure": failure,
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

func (r *SQLiteRepository) ConfirmChangeSet(ctx context.Context, id string, now time.Time, sessionID string) (domain.ChangeSet, error) {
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
		if item.SessionID != "" && item.SessionID != sessionID {
			return ErrSessionMismatch
		}
		if item.SessionID != "" {
			var session managementSessionRecord
			if err := tx.Where("id = ?", item.SessionID).Take(&session).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrSessionMismatch
				}
				return err
			}
			activeSession, err := session.toDomain()
			if err != nil {
				return err
			}
			if !activeSession.ExpiresAt.After(now.UTC()) || !activeSession.AbsoluteExpiresAt.After(now.UTC()) {
				return ErrSessionMismatch
			}
		}
		if item.ConfirmationDeadline == nil || !item.ConfirmationDeadline.After(now.UTC()) {
			return ErrConfirmationExpired
		}
		update := tx.Model(&changeSetRecord{}).Where("id = ? AND state = ?", id, domain.ChangeSetPendingConfirmation).Updates(map[string]any{
			"state": domain.ChangeSetConfirmed, "confirmation_deadline": nil, "failure": "",
		})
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

func (r *SQLiteRepository) ChangeSet(ctx context.Context, id string) (domain.ChangeSet, error) {
	record, err := findChangeSet(r.db.WithContext(ctx), id)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	return record.toDomain()
}

func (r *SQLiteRepository) LatestActiveChangeSet(ctx context.Context) (*domain.ChangeSet, error) {
	var record changeSetRecord
	err := r.db.WithContext(ctx).Where("state IN ?", activeChangeSetStates).Order("created_at DESC").Take(&record).Error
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
	if err := r.db.WithContext(ctx).Where("state = ?", domain.ChangeSetPendingConfirmation).Order("created_at").Find(&records).Error; err != nil {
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

func findChangeSet(db *gorm.DB, id string) (changeSetRecord, error) {
	var record changeSetRecord
	err := db.Where("id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record, ErrNotFound
	}
	return record, err
}
