package service

import (
	"context"
	"errors"
	"fmt"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/store"
	"routeforge/internal/transaction"
)

func (s *ChangeSetExecutionService) Confirm(ctx context.Context, id string) (item domain.ChangeSet, resultErr error) {
	item.ID = id
	defer func() { recordChangeSetAudit(s.audit, ctx, "changeset.confirm", item, resultErr) }()
	principal := security.PrincipalFromContext(ctx)
	confirmed, err := s.repository.ConfirmChangeSet(ctx, id, s.now().UTC(), principal.SessionID)
	if confirmed.ID != "" {
		item = confirmed
	}
	if !errors.Is(err, store.ErrConfirmationExpired) {
		return item, err
	}
	rolledBack, rollbackErr := s.Rollback(ctx, id)
	return rolledBack, errors.Join(err, rollbackErr)
}

// RollbackExpired is safe to call at startup and from a periodic scheduler.
func (s *ChangeSetExecutionService) RollbackExpired(ctx context.Context) error {
	items, err := s.repository.PendingConfirmationChangeSets(ctx)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	var rollbackErrors []error
	for _, item := range items {
		sessionActive := true
		if item.SessionID != "" {
			sessionActive, err = s.repository.ManagementSessionActive(ctx, item.SessionID, now)
			if err != nil {
				rollbackErrors = append(rollbackErrors, fmt.Errorf("check management session for changeset %s: %w", item.ID, err))
				continue
			}
		}
		deadlineActive := item.ConfirmationDeadline != nil && item.ConfirmationDeadline.After(now)
		if deadlineActive && sessionActive {
			continue
		}
		systemContext := security.WithPrincipal(ctx, security.Principal{Actor: "system", Source: "recovery_scheduler"})
		if _, err := s.Rollback(systemContext, item.ID); err != nil {
			rollbackErrors = append(rollbackErrors, fmt.Errorf("rollback expired changeset %s: %w", item.ID, err))
		}
	}
	return errors.Join(rollbackErrors...)
}

func (s *ChangeSetExecutionService) Rollback(ctx context.Context, id string) (item domain.ChangeSet, resultErr error) {
	item.ID = id
	defer func() { recordChangeSetAudit(s.audit, ctx, "changeset.rollback", item, resultErr) }()
	loaded, err := s.repository.ChangeSet(ctx, id)
	if err != nil {
		return item, err
	}
	item = loaded
	if item.State != domain.ChangeSetPendingConfirmation {
		return item, fmt.Errorf("%w: changeset %s is not pending confirmation", store.ErrChangeSetStateConflict, id)
	}
	config, err := frozenConfig(item)
	if err != nil {
		return item, err
	}
	if s.participants == nil {
		return item, fmt.Errorf("no transaction participant factory is configured")
	}
	participants, err := s.buildForRestore(ctx, config)
	if err != nil {
		return item, fmt.Errorf("build transaction participants: %w", err)
	}
	durable, err := s.repository.ChangeSetSnapshots(ctx, id)
	if err != nil {
		return item, err
	}
	snapshots := make([]transaction.Snapshot, len(durable))
	for index, snapshot := range durable {
		snapshots[index] = transaction.Snapshot{Participant: snapshot.Participant, Content: snapshot.Content}
	}
	rollingBack, err := s.repository.TransitionChangeSet(ctx, id, domain.ChangeSetPendingConfirmation, domain.ChangeSetRollingBack, nil, "")
	if err != nil {
		return item, err
	}
	if err := transaction.Restore(ctx, participants, snapshots); err != nil {
		recoveryContext, cancel := detachedExecutionContext(ctx)
		defer cancel()
		failed, transitionErr := s.repository.TransitionChangeSet(recoveryContext, id, domain.ChangeSetRollingBack, domain.ChangeSetFailed, nil, err.Error())
		return failed, errors.Join(err, transitionErr)
	}
	recoveryContext, cancel := detachedExecutionContext(ctx)
	defer cancel()
	rolledBack, err := s.repository.TransitionChangeSet(recoveryContext, id, domain.ChangeSetRollingBack, domain.ChangeSetRolledBack, nil, "")
	if err != nil {
		return rollingBack, err
	}
	return rolledBack, nil
}

// Recovery factories must not require the target topology to still exist.
// Keep the fallback for factories whose Build is already discovery-independent.
func (s *ChangeSetExecutionService) buildForRestore(ctx context.Context, config domain.ConfigSnapshot) ([]transaction.Participant, error) {
	if factory, ok := s.participants.(interface {
		BuildForConfigRestore(context.Context, domain.ConfigSnapshot) ([]transaction.Participant, error)
	}); ok {
		return factory.BuildForConfigRestore(ctx, config)
	}
	if factory, ok := s.participants.(interface {
		BuildForRestore(context.Context) ([]transaction.Participant, error)
	}); ok {
		return factory.BuildForRestore(ctx)
	}
	return s.participants.Build(ctx, config)
}

func (s *ChangeSetExecutionService) finishAutomaticRollback(ctx context.Context, item domain.ChangeSet, cause error) (domain.ChangeSet, error) {
	rollingBack, transitionErr := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetApplying, domain.ChangeSetRollingBack, nil, cause.Error())
	if transitionErr != nil {
		return item, errors.Join(cause, transitionErr)
	}
	var executionErr *transaction.ExecutionError
	if errors.As(cause, &executionErr) && executionErr.RestoreError != nil {
		failed, err := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetRollingBack, domain.ChangeSetFailed, nil, cause.Error())
		return failed, errors.Join(cause, err)
	}
	rolledBack, err := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetRollingBack, domain.ChangeSetRolledBack, nil, cause.Error())
	if err != nil {
		return rollingBack, errors.Join(cause, err)
	}
	return rolledBack, cause
}
