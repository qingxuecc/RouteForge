package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/transaction"
)

type ChangeSetExecutionRepository interface {
	ChangeSet(context.Context, string) (domain.ChangeSet, error)
	ClaimChangeSetForApply(context.Context, string, string, string) (domain.ChangeSet, error)
	TransitionChangeSet(context.Context, string, domain.ChangeSetState, domain.ChangeSetState, *time.Time, string) (domain.ChangeSet, error)
	SaveChangeSetSnapshots(context.Context, string, []domain.ChangeSetSnapshot) error
	ChangeSetSnapshots(context.Context, string) ([]domain.ChangeSetSnapshot, error)
	PendingConfirmationChangeSets(context.Context) ([]domain.ChangeSet, error)
	ConfirmChangeSet(context.Context, string, time.Time, string) (domain.ChangeSet, error)
	ManagementSessionActive(context.Context, string, time.Time) (bool, error)
}

type ParticipantFactory interface {
	Build(context.Context, domain.ConfigSnapshot) ([]transaction.Participant, error)
}

type ChangeSetExecutionService struct {
	repository          ChangeSetExecutionRepository
	participants        ParticipantFactory
	confirmationTimeout time.Duration
	now                 func() time.Time
	audit               AuditRecorder
}

const executionRecoveryTimeout = 30 * time.Second

func NewChangeSetExecutionService(repository ChangeSetExecutionRepository, participants ParticipantFactory, confirmationTimeout time.Duration, audit ...AuditRecorder) *ChangeSetExecutionService {
	if confirmationTimeout <= 0 {
		confirmationTimeout = time.Minute
	}
	service := &ChangeSetExecutionService{repository: repository, participants: participants, confirmationTimeout: confirmationTimeout, now: time.Now}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

// Apply claims a validated ChangeSet, persists all backend snapshots, and only
// then permits host mutation. Participant failures are rolled back by the
// transaction package before the durable state is finalized.
func (s *ChangeSetExecutionService) Apply(ctx context.Context, id string) (item domain.ChangeSet, resultErr error) {
	item.ID = id
	defer func() { recordChangeSetAudit(s.audit, ctx, "changeset.apply", item, resultErr) }()
	principal := security.PrincipalFromContext(ctx)
	claimed, err := s.repository.ClaimChangeSetForApply(ctx, id, principal.Actor, principal.SessionID)
	if err != nil {
		return item, err
	}
	item = claimed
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

func detachedExecutionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), executionRecoveryTimeout)
}

func (s *ChangeSetExecutionService) failBeforeMutation(ctx context.Context, item domain.ChangeSet, cause error) (domain.ChangeSet, error) {
	recoveryContext, cancel := detachedExecutionContext(ctx)
	defer cancel()
	failed, err := s.repository.TransitionChangeSet(recoveryContext, item.ID, domain.ChangeSetApplying, domain.ChangeSetFailed, nil, cause.Error())
	return failed, errors.Join(cause, err)
}
