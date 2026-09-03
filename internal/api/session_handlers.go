package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/security"
)

func (s *Server) createSession(c *gin.Context) {
	bootstrapToken := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
	session, credentials, err := s.sessions.Create(c.Request.Context(), bootstrapToken, remoteSource(c.Request.RemoteAddr))
	if err != nil {
		s.recordSessionAudit(c, "session.create", "anonymous", "failure", map[string]any{"error": err.Error()})
		writeError(c, http.StatusUnauthorized, "invalid_bootstrap_token", "the admin bootstrap token is invalid")
		return
	}
	s.setSessionCookies(c, credentials)
	s.recordSessionAudit(c, "session.create", session.Actor, "success", map[string]any{"sessionId": session.ID, "expiresAt": session.ExpiresAt})
	credentials.Token = ""
	c.JSON(http.StatusCreated, credentials)
}

func (s *Server) keepAliveSession(c *gin.Context) {
	principal := security.PrincipalFromContext(c.Request.Context())
	session, err := s.sessions.KeepAlive(c.Request.Context(), principal.SessionID)
	if err != nil {
		writeError(c, http.StatusUnauthorized, "session_expired", "the management session expired")
		return
	}
	if token, cookieAuthentication := sessionToken(c); cookieAuthentication {
		csrfToken, _ := c.Cookie(security.CSRFCookieName)
		s.setSessionCookies(c, security.SessionCredentials{
			Token: token, CSRFToken: csrfToken, Actor: session.Actor, ExpiresAt: session.ExpiresAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"actor": session.Actor, "expiresAt": session.ExpiresAt})
}

func (s *Server) deleteSession(c *gin.Context) {
	principal := security.PrincipalFromContext(c.Request.Context())
	if err := s.sessions.Revoke(c.Request.Context(), principal.SessionID); err != nil {
		s.recordSessionAudit(c, "session.delete", principal.Actor, "failure", map[string]any{"error": err.Error()})
		writeError(c, http.StatusInternalServerError, "session_delete_failed", "the management session could not be deleted")
		return
	}
	s.clearSessionCookies(c)
	s.recordSessionAudit(c, "session.delete", principal.Actor, "success", map[string]any{"sessionId": principal.SessionID})
	c.Status(http.StatusNoContent)
}

func (s *Server) listAuditEvents(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_limit", "limit must be between 1 and 100")
		return
	}
	items, err := s.audit.List(c.Request.Context(), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "audit_unavailable", "audit events are unavailable")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) setSessionCookies(c *gin.Context, credentials security.SessionCredentials) {
	maxAge := int(time.Until(credentials.ExpiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: security.SessionCookieName, Value: credentials.Token, Path: "/api/v1", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: security.CSRFCookieName, Value: credentials.CSRFToken, Path: "/", MaxAge: maxAge,
		HttpOnly: false, Secure: s.secureCookies, SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearSessionCookies(c *gin.Context) {
	for _, name := range []string{security.SessionCookieName, security.CSRFCookieName} {
		path := "/api/v1"
		if name == security.CSRFCookieName {
			path = "/"
		}
		http.SetCookie(c.Writer, &http.Cookie{
			Name: name, Value: "", Path: path, MaxAge: -1, HttpOnly: name == security.SessionCookieName,
			Secure: s.secureCookies, SameSite: http.SameSiteStrictMode,
		})
	}
}

func (s *Server) recordSessionAudit(c *gin.Context, action, actor, result string, details map[string]any) {
	if s.audit == nil {
		return
	}
	raw, _ := json.Marshal(details)
	s.audit.Record(c.Request.Context(), domain.AuditEvent{
		Actor: actor, Source: remoteSource(c.Request.RemoteAddr), RequestID: c.GetString(requestIDKey),
		Action: action, ObjectType: "session", ObjectID: "management", Result: result, Details: raw,
	})
}
