package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

func (s *Server) writeChangeSetExecutionError(c *gin.Context, item domain.ChangeSet, err error) {
	switch {
	case errors.Is(err, store.ErrGenerationConflict),
		errors.Is(err, store.ErrActiveChangeSet),
		errors.Is(err, store.ErrChangeSetStateConflict),
		errors.Is(err, store.ErrConfirmationExpired),
		errors.Is(err, store.ErrSessionMismatch),
		errors.Is(err, store.ErrNotFound):
		s.writeServiceError(c, err)
	default:
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"code":      "changeset_execution_failed",
			"message":   "the changeset operation failed; inspect the returned state and failure details",
			"changeSet": item,
		})
	}
}

func (s *Server) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrGenerationConflict):
		writeError(c, http.StatusConflict, "generation_conflict", "the configuration was modified; refresh before trying again")
	case errors.Is(err, store.ErrActiveChangeSet):
		writeError(c, http.StatusConflict, "changeset_active", "configuration editing is locked while a changeset is active")
	case errors.Is(err, store.ErrChangeSetStateConflict):
		writeError(c, http.StatusConflict, "changeset_state_conflict", "the changeset state changed; refresh before trying again")
	case errors.Is(err, store.ErrConfirmationExpired):
		writeError(c, http.StatusConflict, "confirmation_expired", "the confirmation deadline expired and the changeset must be rolled back")
	case errors.Is(err, store.ErrSessionMismatch):
		writeError(c, http.StatusForbidden, "session_mismatch", "the changeset belongs to another management session")
	case errors.Is(err, store.ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "the requested resource was not found")
	case errors.Is(err, store.ErrDefaultSegment):
		writeError(c, http.StatusConflict, "default_segment", "the default LAN segment cannot be deleted or converted")
	default:
		writeError(c, http.StatusUnprocessableEntity, "validation_failed", err.Error())
	}
}

func bindJSON(c *gin.Context, value any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	return c.ShouldBindJSON(value)
}

func ifMatch(c *gin.Context) (int64, bool) {
	value := strings.Trim(c.GetHeader("If-Match"), `"`)
	generation, err := strconv.ParseInt(value, 10, 64)
	if err != nil || generation < 0 {
		writeError(c, http.StatusPreconditionRequired, "if_match_required", "a non-negative If-Match generation is required")
		return 0, false
	}
	return generation, true
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}
