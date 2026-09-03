package daemon

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"
)

type expiredChangeSetRollback interface {
	RollbackExpired(context.Context) error
}

// RecoveryScheduler resumes persisted confirmation deadlines at startup and
// keeps checking them while the daemon is running. Startup recovery is
// synchronous so the API is never served over a known-expired network state.
type RecoveryScheduler struct {
	execution expiredChangeSetRollback
	interval  time.Duration
	logger    *slog.Logger
}

func NewRecoveryScheduler(execution expiredChangeSetRollback, interval time.Duration, logger *slog.Logger) *RecoveryScheduler {
	if interval <= 0 {
		interval = time.Second
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &RecoveryScheduler{execution: execution, interval: interval, logger: logger}
}

func (s *RecoveryScheduler) Start(ctx context.Context) error {
	if s.execution == nil {
		return fmt.Errorf("recovery scheduler requires a ChangeSet execution service")
	}
	if err := s.execution.RollbackExpired(ctx); err != nil {
		return fmt.Errorf("recover expired changesets at startup: %w", err)
	}
	go s.run(ctx)
	return nil
}

func (s *RecoveryScheduler) run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.execution.RollbackExpired(ctx); err != nil {
				s.logger.Error("rollback expired changesets", "error", err)
			}
		}
	}
}
