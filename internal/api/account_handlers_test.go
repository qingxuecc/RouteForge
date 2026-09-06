package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"routeforge/internal/security"
	"routeforge/internal/store"
)

func TestFirstAdminSetupEnablesPasswordLogin(t *testing.T) {
	handler := newIdentityTestHandler(t)

	status := requestFrom(t, handler, http.MethodGet, "/api/v1/setup/status", "", "127.0.0.1:10000")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"initialized":false`) || !strings.Contains(status.Body.String(), `"setupAllowed":true`) {
		t.Fatalf("initial setup status = %d, body = %q", status.Code, status.Body.String())
	}

	setup := requestFrom(t, handler, http.MethodPost, "/api/v1/setup", `{"username":"Admin","password":"a secure password"}`, "127.0.0.1:10000")
	if setup.Code != http.StatusCreated || strings.Contains(setup.Body.String(), "password") {
		t.Fatalf("setup = %d, body = %q", setup.Code, setup.Body.String())
	}
	var account struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(setup.Body.Bytes(), &account); err != nil || account.Username != "admin" {
		t.Fatalf("account = %#v, error = %v", account, err)
	}

	login := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"ADMIN","password":"a secure password"}`, "127.0.0.1:10000")
	if login.Code != http.StatusCreated || strings.Contains(login.Body.String(), "a secure password") {
		t.Fatalf("login = %d, body = %q", login.Code, login.Body.String())
	}
	if len(login.Result().Cookies()) != 2 {
		t.Fatalf("login cookies = %#v", login.Result().Cookies())
	}

	duplicate := requestFrom(t, handler, http.MethodPost, "/api/v1/setup", `{"username":"other","password":"another secure password"}`, "127.0.0.1:10000")
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate setup = %d, body = %q", duplicate.Code, duplicate.Body.String())
	}
}

func TestPasswordLoginIsRateLimitedByAccountAndSource(t *testing.T) {
	handler := newIdentityTestHandler(t)
	setup := requestFrom(t, handler, http.MethodPost, "/api/v1/setup", `{"username":"admin","password":"a secure password"}`, "127.0.0.1:10000")
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup = %d, body = %q", setup.Code, setup.Body.String())
	}
	for attempt := 1; attempt <= 5; attempt++ {
		response := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"wrong password value"}`, "127.0.0.1:10000")
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, body = %q", attempt, response.Code, response.Body.String())
		}
	}
	limited := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"a secure password"}`, "127.0.0.1:10000")
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") == "" {
		t.Fatalf("limited login = %d, headers = %#v, body = %q", limited.Code, limited.Header(), limited.Body.String())
	}
}

func TestAdminCanChangePasswordAndAllSessionsAreRevoked(t *testing.T) {
	handler := newIdentityTestHandler(t)
	setup := requestFrom(t, handler, http.MethodPost, "/api/v1/setup", `{"username":"admin","password":"a secure password"}`, "127.0.0.1:10000")
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup = %d, body = %q", setup.Code, setup.Body.String())
	}
	login := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"a secure password"}`, "127.0.0.1:10000")
	var sessionCookie, csrfCookie *http.Cookie
	for _, cookie := range login.Result().Cookies() {
		switch cookie.Name {
		case security.SessionCookieName:
			sessionCookie = cookie
		case security.CSRFCookieName:
			csrfCookie = cookie
		}
	}
	changed := authenticatedRequest(handler, http.MethodPut, "/api/v1/account/password",
		`{"currentPassword":"a secure password","newPassword":"a newer secure password"}`,
		sessionCookie, csrfCookie, csrfCookie.Value)
	if changed.Code != http.StatusNoContent {
		t.Fatalf("change password = %d, body = %q", changed.Code, changed.Body.String())
	}
	oldLogin := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"a secure password"}`, "127.0.0.1:10001")
	if oldLogin.Code != http.StatusUnauthorized {
		t.Fatalf("old login = %d, body = %q", oldLogin.Code, oldLogin.Body.String())
	}
	newLogin := requestFrom(t, handler, http.MethodPost, "/api/v1/session", `{"username":"admin","password":"a newer secure password"}`, "127.0.0.1:10002")
	if newLogin.Code != http.StatusCreated {
		t.Fatalf("new login = %d, body = %q", newLogin.Code, newLogin.Body.String())
	}
}

func newIdentityTestHandler(t *testing.T) http.Handler {
	t.Helper()
	database, err := store.OpenSQLite("file:" + strings.ReplaceAll(t.Name(), "/", "-") + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	sqlDatabase, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDatabase.Close() })
	repository := store.NewSQLiteRepository(database)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	identity, err := security.NewIdentityManager(repository, 30*time.Minute, 12*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := security.NewSourcePolicy([]string{"127.0.0.0/8"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler, _ := newTestHandler(WithSecurity(identity, &auditApplicationStub{}, false), WithSourcePolicy(policy))
	return handler
}

func requestFrom(t *testing.T, handler http.Handler, method, path, body, remoteAddress string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.RemoteAddr = remoteAddress
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
