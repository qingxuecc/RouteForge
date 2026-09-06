package store

import (
	"context"
	"encoding/json"
	"errors"

	"gorm.io/gorm"

	"routeforge/internal/domain"
)

// RuntimeConfiguration returns the configuration that is authoritative for
// asynchronous host controllers. Draft rows are deliberately not consulted
// once at least one ChangeSet has been confirmed.
func (r *SQLiteRepository) RuntimeConfiguration(ctx context.Context) (domain.ConfigSnapshot, bool, error) {
	database := r.db.WithContext(ctx)
	var active changeSetRecord
	err := database.Where("state IN ?", []string{string(domain.ChangeSetApplying), string(domain.ChangeSetPendingConfirmation), string(domain.ChangeSetRollingBack)}).Order("created_at DESC").Take(&active).Error
	if err == nil {
		state := domain.ChangeSetState(active.State)
		if state != domain.ChangeSetPendingConfirmation {
			return domain.ConfigSnapshot{}, false, nil
		}
		config, decodeErr := decodeRuntimeConfig(active.Config)
		return config, true, decodeErr
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ConfigSnapshot{}, false, err
	}

	var confirmed changeSetRecord
	err = database.Where("state = ?", domain.ChangeSetConfirmed).Order("created_at DESC").Take(&confirmed).Error
	if err == nil {
		config, decodeErr := decodeRuntimeConfig(confirmed.Config)
		return config, true, decodeErr
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ConfigSnapshot{}, false, err
	}
	// No ChangeSet has ever established host state. Returning draft rows here
	// would let a background controller bypass the transaction boundary.
	return domain.ConfigSnapshot{}, false, nil
}

func decodeRuntimeConfig(raw string) (domain.ConfigSnapshot, error) {
	var config domain.ConfigSnapshot
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return config, err
	}
	return config, nil
}
