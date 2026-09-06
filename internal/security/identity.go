package security

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

var ErrAlreadyInitialized = errors.New("administrator account is already initialized")
var ErrInvalidCredentials = errors.New("invalid username or password")
var ErrInvalidUsername = errors.New("username must contain 3-32 lowercase letters, digits, dots, underscores, or hyphens")
var ErrInvalidPassword = errors.New("password must contain 12-128 characters")
var ErrRateLimited = errors.New("too many failed login attempts")

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

type IdentityRepository interface {
	AdminAccount(context.Context) (domain.AdminAccount, error)
	CreateAdminAccount(context.Context, domain.AdminAccount) error
	ReplaceAdminPassword(context.Context, int, string, string, time.Time) error
	CreateManagementSession(context.Context, domain.ManagementSession) error
	ManagementSessionByTokenHash(context.Context, string) (domain.ManagementSession, error)
	RefreshManagementSession(context.Context, string, time.Time, time.Time) (domain.ManagementSession, error)
	DeleteManagementSession(context.Context, string) error
}

type IdentityManager struct {
	repository  IdentityRepository
	idleTTL     time.Duration
	absoluteTTL time.Duration
	dummyHash   string
	now         func() time.Time
	mu          sync.Mutex
	attempts    map[string]loginAttempt
}

type loginAttempt struct {
	windowStart time.Time
	failures    int
}

const loginWindow = 15 * time.Minute
const loginFailureLimit = 5

func NewIdentityManager(repository IdentityRepository, idleTTL, absoluteTTL time.Duration) (*IdentityManager, error) {
	if repository == nil {
		return nil, fmt.Errorf("identity repository is required")
	}
	if idleTTL <= 0 {
		idleTTL = 30 * time.Minute
	}
	if absoluteTTL <= 0 || absoluteTTL < idleTTL {
		absoluteTTL = 12 * time.Hour
	}
	dummyHash, err := hashPassword("routeforge dummy password")
	if err != nil {
		return nil, err
	}
	return &IdentityManager{
		repository: repository, idleTTL: idleTTL, absoluteTTL: absoluteTTL,
		dummyHash: dummyHash, now: time.Now, attempts: make(map[string]loginAttempt),
	}, nil
}

func (m *IdentityManager) SetupStatus(ctx context.Context) (bool, error) {
	_, err := m.repository.AdminAccount(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (m *IdentityManager) Setup(ctx context.Context, username, password, _ string) (domain.AdminAccount, error) {
	username = normalizeUsername(username)
	if !usernamePattern.MatchString(username) {
		return domain.AdminAccount{}, ErrInvalidUsername
	}
	if err := validatePassword(password); err != nil {
		return domain.AdminAccount{}, err
	}
	digest, err := hashPassword(password)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	now := m.now().UTC()
	account := domain.AdminAccount{ID: 1, Username: username, PasswordHash: digest, CreatedAt: now, UpdatedAt: now}
	// Serialize expensive first-setup attempts in-process; the database singleton
	// remains the cross-process source of truth.
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.repository.CreateAdminAccount(ctx, account); err != nil {
		if errors.Is(err, store.ErrAlreadyInitialized) {
			return domain.AdminAccount{}, ErrAlreadyInitialized
		}
		return domain.AdminAccount{}, err
	}
	return account, nil
}

func (m *IdentityManager) Create(ctx context.Context, username, password, source string) (domain.ManagementSession, SessionCredentials, error) {
	username = normalizeUsername(username)
	key := source + "\x00" + username
	now := m.now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.attempts) >= 4096 {
		for attemptKey, existing := range m.attempts {
			if now.Sub(existing.windowStart) >= loginWindow {
				delete(m.attempts, attemptKey)
			}
		}
		if _, exists := m.attempts[key]; !exists && len(m.attempts) >= 4096 {
			return domain.ManagementSession{}, SessionCredentials{}, ErrRateLimited
		}
	}
	attempt := m.attempts[key]
	if attempt.windowStart.IsZero() || now.Sub(attempt.windowStart) >= loginWindow {
		attempt = loginAttempt{windowStart: now}
	}
	if attempt.failures >= loginFailureLimit {
		m.attempts[key] = attempt
		return domain.ManagementSession{}, SessionCredentials{}, ErrRateLimited
	}
	account, err := m.repository.AdminAccount(ctx)
	if errors.Is(err, store.ErrNotFound) {
		_ = verifyPassword(m.dummyHash, password)
		attempt.failures++
		m.attempts[key] = attempt
		return domain.ManagementSession{}, SessionCredentials{}, ErrInvalidCredentials
	}
	if err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	if username != account.Username || !verifyPassword(account.PasswordHash, password) {
		attempt.failures++
		m.attempts[key] = attempt
		return domain.ManagementSession{}, SessionCredentials{}, ErrInvalidCredentials
	}
	delete(m.attempts, key)
	token, err := randomToken()
	if err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	csrfToken, err := randomToken()
	if err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	absoluteExpiresAt := now.Add(m.absoluteTTL)
	session := domain.ManagementSession{
		ID: uuid.NewString(), AccountID: account.ID, TokenHash: hashToken(token), CSRFHash: hashToken(csrfToken),
		Actor: account.Username, Source: source, CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(m.idleTTL), AbsoluteExpiresAt: absoluteExpiresAt,
	}
	if err := m.repository.CreateManagementSession(ctx, session); err != nil {
		return domain.ManagementSession{}, SessionCredentials{}, err
	}
	return session, SessionCredentials{Token: token, CSRFToken: csrfToken, Actor: session.Actor, ExpiresAt: session.ExpiresAt}, nil
}

func (m *IdentityManager) Authenticate(ctx context.Context, token string) (domain.ManagementSession, error) {
	if token == "" {
		return domain.ManagementSession{}, ErrUnauthenticated
	}
	session, err := m.repository.ManagementSessionByTokenHash(ctx, hashToken(token))
	now := m.now().UTC()
	if err != nil || !session.ExpiresAt.After(now) || !session.AbsoluteExpiresAt.After(now) {
		return domain.ManagementSession{}, ErrUnauthenticated
	}
	return session, nil
}

func (m *IdentityManager) ValidateCSRF(session domain.ManagementSession, csrfToken string) error {
	expected, err := hexDigest(session.CSRFHash)
	if err != nil || !constantTimeToken(expected, csrfToken) {
		return ErrInvalidCSRF
	}
	return nil
}

func (m *IdentityManager) KeepAlive(ctx context.Context, id string) (domain.ManagementSession, error) {
	now := m.now().UTC()
	session, err := m.repository.RefreshManagementSession(ctx, id, now, now.Add(m.idleTTL))
	if err != nil {
		return domain.ManagementSession{}, ErrUnauthenticated
	}
	return session, nil
}

func (m *IdentityManager) Revoke(ctx context.Context, id string) error {
	return m.repository.DeleteManagementSession(ctx, id)
}

func (m *IdentityManager) ChangePassword(ctx context.Context, currentPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	account, err := m.repository.AdminAccount(ctx)
	if err != nil || !verifyPassword(account.PasswordHash, currentPassword) {
		return ErrInvalidCredentials
	}
	nextHash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	return m.repository.ReplaceAdminPassword(ctx, account.ID, account.PasswordHash, nextHash, m.now().UTC())
}

func normalizeUsername(username string) string { return strings.ToLower(strings.TrimSpace(username)) }
