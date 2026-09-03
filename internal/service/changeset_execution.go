package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/store"
	"routeforge/internal/transaction"
)

type ChangeSetExecutionRepository interface {
	ChangeSet(context.Context, string) (domain.ChangeSet, error)
	ClaimChangeSetForApply(context.Context, string) (domain.ChangeSet, error)
	TransitionChangeSet(context.Context, string, domain.ChangeSetState, domain.ChangeSetState, *time.Time, string) (domain.ChangeSet, error)
	SaveChangeSetSnapshots(context.Context, string, []domain.ChangeSetSnapshot) error
	ChangeSetSnapshots(context.Context, string) ([]domain.ChangeSetSnapshot, error)
	PendingConfirmationChangeSets(context.Context) ([]domain.ChangeSet, error)
	ConfirmChangeSet(context.Context, string, time.Time) (domain.ChangeSet, error)
}

type ParticipantFactory interface {
	Build(context.Context, domain.ConfigSnapshot) ([]transaction.Participant, error)
}

type ChangeSetExecutionService struct {
	repository          ChangeSetExecutionRepository
	participants        ParticipantFactory
	confirmationTimeout time.Duration
	now                 func() time.Time
}

const executionRecoveryTimeout = 30 * time.Second

func NewChangeSetExecutionService(repository ChangeSetExecutionRepository, participants ParticipantFactory, confirmationTimeout time.Duration) *ChangeSetExecutionService {
	if confirmationTimeout <= 0 {
		confirmationTimeout = time.Minute
	}
	return &ChangeSetExecutionService{repository: repository, participants: participants, confirmationTimeout: confirmationTimeout, now: time.Now}
}

// Apply claims a validated ChangeSet, persists all backend snapshots, and only
// then permits host mutation. Participant failures are rolled back by the
// transaction package before the durable state is finalized.
func (s *ChangeSetExecutionService) Apply(ctx context.Context, id string) (domain.ChangeSet, error) {
	item, err := s.repository.ClaimChangeSetForApply(ctx, id)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	config, err := frozenConfig(item)
	if err != nil {
		return s.failBeforeMutation(ctx, item, err)
	}
	if err := validateFrozenPlan(item); err != nil {
		return s.failBeforeMutation(ctx, item, err)
	}
	if s.participants == nil {
		return s.failBeforeMutation(ctx, item, fmt.Errorf("no transaction participant factory is configured"))
	}
	participants, err := s.participants.Build(ctx, config)
	if err != nil {
		return s.failBeforeMutation(ctx, item, fmt.Errorf("build transaction participants: %w", err))
	}
	if len(participants) == 0 {
		return s.failBeforeMutation(ctx, item, fmt.Errorf("transaction has no participants"))
	}
	snapshots, err := transaction.Capture(ctx, participants)
	if err != nil {
		return s.failBeforeMutation(ctx, item, err)
	}
	durable := make([]domain.ChangeSetSnapshot, len(snapshots))
	for index, snapshot := range snapshots {
		durable[index] = domain.ChangeSetSnapshot{ChangeSetID: id, Position: index, Participant: snapshot.Participant, Content: snapshot.Content, CreatedAt: s.now().UTC()}
	}
	if err := s.repository.SaveChangeSetSnapshots(ctx, id, durable); err != nil {
		return s.failBeforeMutation(ctx, item, fmt.Errorf("persist transaction snapshots: %w", err))
	}
	if err := transaction.Apply(ctx, participants, snapshots); err != nil {
		recoveryContext, cancel := detachedExecutionContext(ctx)
		defer cancel()
		return s.finishAutomaticRollback(recoveryContext, item, err)
	}
	recoveryContext, cancel := detachedExecutionContext(ctx)
	defer cancel()
	deadline := s.now().UTC().Add(s.confirmationTimeout)
	pending, err := s.repository.TransitionChangeSet(recoveryContext, id, domain.ChangeSetApplying, domain.ChangeSetPendingConfirmation, &deadline, "")
	if err != nil {
		// Host changes are live but the confirmation window was not persisted.
		// Restore immediately rather than leaving an untracked network state.
		restoreErr := transaction.Restore(recoveryContext, participants, snapshots)
		combined := &transaction.ExecutionError{Cause: fmt.Errorf("persist pending confirmation: %w", err), RestoreError: restoreErr}
		return s.finishAutomaticRollback(recoveryContext, item, combined)
	}
	return pending, nil
}

func (s *ChangeSetExecutionService) Confirm(ctx context.Context, id string) (domain.ChangeSet, error) {
	item, err := s.repository.ConfirmChangeSet(ctx, id, s.now().UTC())
	if !errors.Is(err, store.ErrConfirmationExpired) {
		return item, err
	}
	rolledBack, rollbackErr := s.Rollback(ctx, id)
	return rolledBack, errors.Join(err, rollbackErr)
}

// RollbackExpired is safe to call at startup and from a periodic scheduler.
// Deadlines are parsed by the repository and compared as time values here,
// avoiding timestamp string-ordering edge cases.
func (s *ChangeSetExecutionService) RollbackExpired(ctx context.Context) error {
	items, err := s.repository.PendingConfirmationChangeSets(ctx)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	var rollbackErrors []error
	for _, item := range items {
		if item.ConfirmationDeadline == nil || item.ConfirmationDeadline.After(now) {
			continue
		}
		if _, err := s.Rollback(ctx, item.ID); err != nil {
			rollbackErrors = append(rollbackErrors, fmt.Errorf("rollback expired changeset %s: %w", item.ID, err))
		}
	}
	return errors.Join(rollbackErrors...)
}

func (s *ChangeSetExecutionService) Rollback(ctx context.Context, id string) (domain.ChangeSet, error) {
	item, err := s.repository.ChangeSet(ctx, id)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	if item.State != domain.ChangeSetPendingConfirmation {
		return domain.ChangeSet{}, fmt.Errorf("changeset %s is not pending confirmation", id)
	}
	config, err := frozenConfig(item)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	if s.participants == nil {
		return domain.ChangeSet{}, fmt.Errorf("no transaction participant factory is configured")
	}
	participants, err := s.participants.Build(ctx, config)
	if err != nil {
		return domain.ChangeSet{}, fmt.Errorf("build transaction participants: %w", err)
	}
	durable, err := s.repository.ChangeSetSnapshots(ctx, id)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	snapshots := make([]transaction.Snapshot, len(durable))
	for index, snapshot := range durable {
		snapshots[index] = transaction.Snapshot{Participant: snapshot.Participant, Content: snapshot.Content}
	}
	rollingBack, err := s.repository.TransitionChangeSet(ctx, id, domain.ChangeSetPendingConfirmation, domain.ChangeSetRollingBack, nil, "")
	if err != nil {
		return domain.ChangeSet{}, err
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

func detachedExecutionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), executionRecoveryTimeout)
}

func (s *ChangeSetExecutionService) failBeforeMutation(ctx context.Context, item domain.ChangeSet, cause error) (domain.ChangeSet, error) {
	failed, err := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetApplying, domain.ChangeSetFailed, nil, cause.Error())
	return failed, errors.Join(cause, err)
}

func (s *ChangeSetExecutionService) finishAutomaticRollback(ctx context.Context, item domain.ChangeSet, cause error) (domain.ChangeSet, error) {
	rollingBack, transitionErr := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetApplying, domain.ChangeSetRollingBack, nil, cause.Error())
	if transitionErr != nil {
		return item, errors.Join(cause, transitionErr)
	}
	var executionErr *transaction.ExecutionError
	rollbackFailed := errors.As(cause, &executionErr) && executionErr.RestoreError != nil
	if rollbackFailed {
		failed, err := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetRollingBack, domain.ChangeSetFailed, nil, cause.Error())
		return failed, errors.Join(cause, err)
	}
	rolledBack, err := s.repository.TransitionChangeSet(ctx, item.ID, domain.ChangeSetRollingBack, domain.ChangeSetRolledBack, nil, cause.Error())
	if err != nil {
		return rollingBack, errors.Join(cause, err)
	}
	return rolledBack, cause
}

func frozenConfig(item domain.ChangeSet) (domain.ConfigSnapshot, error) {
	var config domain.ConfigSnapshot
	if err := json.Unmarshal(item.Config, &config); err != nil {
		return domain.ConfigSnapshot{}, fmt.Errorf("decode frozen configuration: %w", err)
	}
	return config, nil
}

func validateFrozenPlan(item domain.ChangeSet) error {
	var result planner.Result
	if err := json.Unmarshal(item.Plan, &result); err != nil {
		return fmt.Errorf("decode frozen plan: %w", err)
	}
	if !result.Valid {
		return ErrPlanInvalid
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity == planner.SeverityWarning && !item.WarningsAcknowledged {
			return ErrWarningsNotAcknowledged
		}
	}
	return nil
}
