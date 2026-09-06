package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"routeforge/internal/security"
	"routeforge/internal/store"
)

func (s *Server) setupStatus(c *gin.Context) {
	initialized, err := s.sessions.SetupStatus(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "setup_status_unavailable", "the setup status is unavailable")
		return
	}
	c.JSON(http.StatusOK, gin.H{"initialized": initialized, "setupAllowed": !initialized && s.sourcePolicy.AllowsSetup(s.clientSource(c))})
}

func (s *Server) changePassword(c *gin.Context) {
	var request struct {
		CurrentPassword string `json:"currentPassword" binding:"required"`
		NewPassword     string `json:"newPassword" binding:"required"`
	}
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", "currentPassword and newPassword are required")
		return
	}
	if err := s.sessions.ChangePassword(c.Request.Context(), request.CurrentPassword, request.NewPassword); err != nil {
		switch {
		case errors.Is(err, store.ErrActiveChangeSet):
			writeError(c, http.StatusConflict, "changeset_active", "finish or roll back the active ChangeSet before changing the password")
		case errors.Is(err, security.ErrInvalidPassword):
			writeError(c, http.StatusUnprocessableEntity, "invalid_new_password", err.Error())
		case errors.Is(err, security.ErrInvalidCredentials), errors.Is(err, store.ErrCredentialConflict):
			writeError(c, http.StatusUnauthorized, "invalid_current_password", "the current password is invalid")
		default:
			writeError(c, http.StatusInternalServerError, "password_change_failed", "the administrator password could not be changed")
		}
		return
	}
	principal := security.PrincipalFromContext(c.Request.Context())
	s.clearSessionCookies(c)
	s.recordSessionAudit(c, "account.password.change", principal.Actor, "success", map[string]any{"sessionsRevoked": true})
	c.Status(http.StatusNoContent)
}

func (s *Server) setupAdmin(c *gin.Context) {
	source := s.clientSource(c)
	if !s.sourcePolicy.AllowsSetup(source) {
		writeError(c, http.StatusForbidden, "setup_source_untrusted", "administrator setup is not allowed from this source")
		return
	}
	var request struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", "username and password are required")
		return
	}
	account, err := s.sessions.Setup(c.Request.Context(), request.Username, request.Password, source)
	if err != nil {
		switch {
		case errors.Is(err, security.ErrAlreadyInitialized):
			writeError(c, http.StatusConflict, "already_initialized", "the administrator account is already initialized")
		case errors.Is(err, security.ErrInvalidUsername), errors.Is(err, security.ErrInvalidPassword):
			writeError(c, http.StatusUnprocessableEntity, "invalid_credentials", err.Error())
		default:
			writeError(c, http.StatusInternalServerError, "setup_failed", "the administrator account could not be initialized")
		}
		return
	}
	s.recordSessionAudit(c, "account.setup", account.Username, "success", map[string]any{"username": account.Username})
	c.JSON(http.StatusCreated, account)
}
