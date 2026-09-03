package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"routeforge/internal/domain"
)

const SessionCookieName = "routeforge_session"
const CSRFCookieName = "routeforge_csrf"

var ErrUnauthenticated = errors.New("authentication required")
var ErrInvalidCSRF = errors.New("invalid CSRF token")

type SessionRepository interface {
	CreateManagementSession(context.Context, domain.ManagementSession) error
	ManagementSessionByTokenHash(context.Context, string) (domain.ManagementSession, error)
	RefreshManagementSession(context.Context, string, time.Time, time.Time) (domain.ManagementSession, error)
	DeleteManagementSession(context.Context, string) error
}

type SessionCredentials struct {
	Token     string    `json:"token,omitempty"`
	CSRFToken string    `json:"csrfToken"`
	Actor     string    `json:"actor"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type SessionManager struct {
	repository    SessionRepository
	bootstrapHash [sha256.Size]byte
	ttl           time.Duration
	now           func() time.Time
}

func NewSessionManager(repository SessionRepository, bootstrapToken string, ttl time.Duration) (*SessionManager, error) {
	bootstrapToken = strings.TrimSpace(bootstrapToken)
	if len(bootstrapToken) < 32 {
		return nil, fmt.Errorf("admin bootstrap token must contain at least 32 characters")
	}
	if ttl <= 0 {
		ttl = 20 * time.Second
	}
	return &SessionManager{repository: repository, bootstrapHash: sha256.Sum256([]byte(bootstrapToken)), ttl: ttl, now: time.Now}, nil
}

func (m *SessionManager) Create(ctx context.Context, bootstrapToken, source string) (domain.ManagementSession, SessionCredentials, error) {
	providedHash := sha256.Sum256([]byte(strings.TrimSpace(bootstrapToken)))
	if subtle.ConstantTimeCompare(providedHash[:], m.bootstrapHash[:]) != 1 {
		return domain.ManagementSession{}, SessionCredentials{}, ErrUnauthenticated
	}
	token, err := randomToken()
	if err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	csrfToken, err := randomToken()
	if err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	now := m.now().UTC()
	session := domain.ManagementSession{
		ID:         uuid.NewString(),
		TokenHash:  hashToken(token),
		CSRFHash:   hashToken(csrfToken),
		Actor:      "admin",
		Source:     source,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(m.ttl),
	}
	if err := m.repository.CreateManagementSession(ctx, session); err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	credentials := SessionCredentials{Token: token, CSRFToken: csrfToken, Actor: session.Actor, ExpiresAt: session.ExpiresAt}
	return session, credentials, nil
}

func (m *SessionManager) Authenticate(ctx context.Context, token string) (domain.ManagementSession, error) {
	if token == "" {
		return domain.ManagementSession{}, ErrUnauthenticated
	}
	session, err := m.repository.ManagementSessionByTokenHash(ctx, hashToken(token))
	if err != nil || !session.ExpiresAt.After(m.now().UTC()) {
		return domain.ManagementSession{}, ErrUnauthenticated
	}
	return session, nil
}

func (m *SessionManager) ValidateCSRF(session domain.ManagementSession, csrfToken string) error {
	expected, err := hex.DecodeString(session.CSRFHash)
	if err != nil {
		return ErrInvalidCSRF
	}
	actual := sha256.Sum256([]byte(csrfToken))
	if subtle.ConstantTimeCompare(expected, actual[:]) != 1 {
		return ErrInvalidCSRF
	}
	return nil
}

func (m *SessionManager) KeepAlive(ctx context.Context, id string) (domain.ManagementSession, error) {
	now := m.now().UTC()
	return m.repository.RefreshManagementSession(ctx, id, now, now.Add(m.ttl))
}

func (m *SessionManager) Revoke(ctx context.Context, id string) error {
	return m.repository.DeleteManagementSession(ctx, id)
}

func randomToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func hashToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
