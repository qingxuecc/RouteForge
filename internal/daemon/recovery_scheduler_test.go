package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type rollbackExpiredStub struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (s *rollbackExpiredStub) RollbackExpired(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.err
}

func (s *rollbackExpiredStub) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestRecoverySchedulerRunsAtStartupAndPeriodically(t *testing.T) {
	execution := &rollbackExpiredStub{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scheduler := NewRecoveryScheduler(execution, time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := scheduler.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for execution.callCount() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if calls := execution.callCount(); calls < 2 {
		t.Fatalf("recovery calls = %d, want startup and periodic calls", calls)
	}
}

func TestRecoverySchedulerRejectsStartupRecoveryFailure(t *testing.T) {
	execution := &rollbackExpiredStub{err: errors.New("restore failed")}
	scheduler := NewRecoveryScheduler(execution, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := scheduler.Start(context.Background()); err == nil {
		t.Fatal("expected startup recovery error")
	}
}
