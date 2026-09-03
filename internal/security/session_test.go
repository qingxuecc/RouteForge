package security

import (
	"context"
	"errors"
	"testing"
	"time"

	"routeforge/internal/domain"
)

type sessionRepositoryStub struct {
	byID   map[string]domain.ManagementSession
	byHash map[string]string
}

func newSessionRepositoryStub() *sessionRepositoryStub {
	return &sessionRepositoryStub{byID: map[string]domain.ManagementSession{}, byHash: map[string]string{}}
}

func (r *sessionRepositoryStub) CreateManagementSession(_ context.Context, session domain.ManagementSession) error {
	r.byID[session.ID] = session
	r.byHash[session.TokenHash] = session.ID
	return nil
}

func (r *sessionRepositoryStub) ManagementSessionByTokenHash(_ context.Context, tokenHash string) (domain.ManagementSession, error) {
	id, ok := r.byHash[tokenHash]
	if !ok {
		return domain.ManagementSession{}, errors.New("not found")
	}
	return r.byID[id], nil
}

func (r *sessionRepositoryStub) RefreshManagementSession(_ context.Context, id string, now, expiresAt time.Time) (domain.ManagementSession, error) {
	session, ok := r.byID[id]
	if !ok || !session.ExpiresAt.After(now) {
		return domain.ManagementSession{}, errors.New("not found")
	}
	session.LastSeenAt = now
	session.ExpiresAt = expiresAt
	r.byID[id] = session
	return session, nil
}

func (r *sessionRepositoryStub) DeleteManagementSession(_ context.Context, id string) error {
	session, ok := r.byID[id]
	if ok {
		delete(r.byHash, session.TokenHash)
		delete(r.byID, id)
	}
	return nil
}

func TestSessionLifecycleStoresOnlyHashedCredentials(t *testing.T) {
	repository := newSessionRepositoryStub()
	manager, err := NewSessionManager(repository, "bootstrap-token-with-at-least-32-characters", 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)
	manager.now = func() time.Time { return now }

	session, credentials, err := manager.Create(context.Background(), "bootstrap-token-with-at-least-32-characters", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Token == "" || credentials.CSRFToken == "" || session.TokenHash == credentials.Token || session.CSRFHash == credentials.CSRFToken {
		t.Fatalf("credentials were not separated from stored hashes: session=%#v credentials=%#v", session, credentials)
	}
	if _, err := manager.Authenticate(context.Background(), credentials.Token); err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if err := manager.ValidateCSRF(session, credentials.CSRFToken); err != nil {
		t.Fatalf("validate CSRF: %v", err)
	}
	if err := manager.ValidateCSRF(session, "wrong"); !errors.Is(err, ErrInvalidCSRF) {
		t.Fatalf("CSRF error = %v", err)
	}

	now = now.Add(10 * time.Second)
	refreshed, err := manager.KeepAlive(context.Background(), session.ID)
	if err != nil || !refreshed.ExpiresAt.Equal(now.Add(20*time.Second)) {
		t.Fatalf("refreshed session = %#v, error = %v", refreshed, err)
	}
	if err := manager.Revoke(context.Background(), session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Authenticate(context.Background(), credentials.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("authentication after revoke = %v", err)
	}
}

func TestSessionRejectsInvalidBootstrapAndExpiredToken(t *testing.T) {
	repository := newSessionRepositoryStub()
	manager, err := NewSessionManager(repository, "bootstrap-token-with-at-least-32-characters", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 3, 10, 0, 0, 0, time.UTC)
	manager.now = func() time.Time { return now }
	if _, _, err := manager.Create(context.Background(), "wrong", "local"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("create error = %v", err)
	}
	_, credentials, err := manager.Create(context.Background(), "bootstrap-token-with-at-least-32-characters", "local")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	if _, err := manager.Authenticate(context.Background(), credentials.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired authentication = %v", err)
	}
}
