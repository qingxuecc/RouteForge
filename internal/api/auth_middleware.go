package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"routeforge/internal/security"
)

const requestIDKey = "request_id"

func (s *Server) requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := uuid.NewString()
		c.Set(requestIDKey, requestID)
		c.Header("X-Request-ID", requestID)
		c.Next()
	}
}

func (s *Server) authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, cookieAuthentication := sessionToken(c)
		session, err := s.sessions.Authenticate(c.Request.Context(), token)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "authentication_required", "a valid management session is required")
			return
		}
		if cookieAuthentication && mutatesState(c.Request.Method) {
			csrfCookie, cookieErr := c.Cookie(security.CSRFCookieName)
			csrfHeader := c.GetHeader("X-CSRF-Token")
			if cookieErr != nil || csrfCookie == "" || csrfCookie != csrfHeader || s.sessions.ValidateCSRF(session, csrfHeader) != nil {
				writeError(c, http.StatusForbidden, "invalid_csrf", "a valid CSRF token is required")
				return
			}
		}
		principal := security.Principal{
			Actor:     session.Actor,
			SessionID: session.ID,
			Source:    remoteSource(c.Request.RemoteAddr),
			RequestID: c.GetString(requestIDKey),
		}
		c.Request = c.Request.WithContext(security.WithPrincipal(c.Request.Context(), principal))
		c.Next()
	}
}

func sessionToken(c *gin.Context) (string, bool) {
	authorization := c.GetHeader("Authorization")
	if strings.HasPrefix(authorization, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer ")), false
	}
	token, err := c.Cookie(security.SessionCookieName)
	return token, err == nil
}

func mutatesState(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func remoteSource(remoteAddress string) string {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err == nil {
		return host
	}
	return remoteAddress
}
