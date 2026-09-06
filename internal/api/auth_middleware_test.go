package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

type sessionApplicationStub struct {
	session domain.ManagementSession
}

func newSessionApplicationStub() *sessionApplicationStub {
	return &sessionApplicationStub{session: domain.ManagementSession{
		ID: "session-1", Actor: "admin", CSRFHash: "csrf-token", ExpiresAt: time.Now().Add(time.Minute),
	}}
}

func (*sessionApplicationStub) SetupStatus(context.Context) (bool, error) { return true, nil }

func (*sessionApplicationStub) Setup(context.Context, string, string, string) (domain.AdminAccount, error) {
	return domain.AdminAccount{}, security.ErrAlreadyInitialized
}

func (s *sessionApplicationStub) Create(_ context.Context, username, password, _ string) (domain.ManagementSession, security.SessionCredentials, error) {
	if username != "admin" || password != "a secure password" {
		return domain.ManagementSession{}, security.SessionCredentials{}, security.ErrUnauthenticated
	}
	return s.session, security.SessionCredentials{Token: "session-token", CSRFToken: "csrf-token", Actor: "admin", ExpiresAt: s.session.ExpiresAt}, nil
}

func (s *sessionApplicationStub) Authenticate(_ context.Context, token string) (domain.ManagementSession, error) {
	if token != "session-token" {
		return domain.ManagementSession{}, security.ErrUnauthenticated
	}
	return s.session, nil
}

func (*sessionApplicationStub) ValidateCSRF(_ domain.ManagementSession, token string) error {
	if token != "csrf-token" {
		return security.ErrInvalidCSRF
	}
	return nil
}

func (s *sessionApplicationStub) KeepAlive(context.Context, string) (domain.ManagementSession, error) {
	return s.session, nil
}

func (*sessionApplicationStub) Revoke(context.Context, string) error { return nil }

func (*sessionApplicationStub) ChangePassword(context.Context, string, string) error { return nil }

type auditApplicationStub struct{ events []domain.AuditEvent }

func (a *auditApplicationStub) Record(_ context.Context, event domain.AuditEvent) {
	a.events = append(a.events, event)
}

func (a *auditApplicationStub) List(context.Context, int) ([]domain.AuditEvent, error) {
	return a.events, nil
}

func TestManagementAPIRequiresSessionAndCSRF(t *testing.T) {
	sessions := newSessionApplicationStub()
	audit := &auditApplicationStub{}
	handler, _ := newTestHandler(WithSecurity(sessions, audit, false))

	unauthenticated := performRequest(handler, http.MethodGet, "/api/v1/status", "", nil)
	if unauthenticated.Code != http.StatusUnauthorized || unauthenticated.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unauthenticated status = %d, request ID = %q", unauthenticated.Code, unauthenticated.Header().Get("X-Request-ID"))
	}

	login := performRequest(handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"a secure password"}`, map[string]string{"Content-Type": "application/json"})
	if login.Code != http.StatusCreated || strings.Contains(login.Body.String(), "session-token") {
		t.Fatalf("login status = %d, body = %q", login.Code, login.Body.String())
	}
	var sessionCookie, csrfCookie *http.Cookie
	for _, cookie := range login.Result().Cookies() {
		switch cookie.Name {
		case security.SessionCookieName:
			sessionCookie = cookie
		case security.CSRFCookieName:
			csrfCookie = cookie
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly || csrfCookie == nil || csrfCookie.HttpOnly || csrfCookie.Path != "/" {
		t.Fatalf("session cookie = %#v, CSRF cookie = %#v", sessionCookie, csrfCookie)
	}

	withoutCSRF := authenticatedRequest(handler, http.MethodPost, "/api/v1/interfaces/ifname:wan0/manage", `{}`, sessionCookie, csrfCookie, "")
	if withoutCSRF.Code != http.StatusForbidden {
		t.Fatalf("without CSRF status = %d, body = %q", withoutCSRF.Code, withoutCSRF.Body.String())
	}
	withCSRF := authenticatedRequest(handler, http.MethodPost, "/api/v1/interfaces/ifname:wan0/manage", `{}`, sessionCookie, csrfCookie, "csrf-token")
	if withCSRF.Code != http.StatusPreconditionRequired {
		t.Fatalf("with CSRF status = %d, body = %q", withCSRF.Code, withCSRF.Body.String())
	}
	keepalive := authenticatedRequest(handler, http.MethodPost, "/api/v1/session/keepalive", "", sessionCookie, csrfCookie, "csrf-token")
	if keepalive.Code != http.StatusOK || len(keepalive.Result().Cookies()) != 2 {
		t.Fatalf("keepalive status = %d, cookies = %#v", keepalive.Code, keepalive.Result().Cookies())
	}
	if len(audit.events) == 0 || audit.events[0].Action != "session.create" {
		t.Fatalf("audit events = %#v", audit.events)
	}
}

func authenticatedRequest(handler http.Handler, method, path, body string, sessionCookie, csrfCookie *http.Cookie, csrfHeader string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(sessionCookie)
	request.AddCookie(csrfCookie)
	if csrfHeader != "" {
		request.Header.Set("X-CSRF-Token", csrfHeader)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
