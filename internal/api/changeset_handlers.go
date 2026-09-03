package api

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/service"
)

func (s *Server) createChangeSet(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request struct {
		AcknowledgeWarnings bool `json:"acknowledgeWarnings"`
	}
	if err := bindJSON(c, &request); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	item, err := s.changesets.Create(c.Request.Context(), expected, request.AcknowledgeWarnings)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrPlanInvalid):
			writeError(c, http.StatusUnprocessableEntity, "plan_invalid", "validate and correct the configuration before creating a changeset")
		case errors.Is(err, service.ErrWarningsNotAcknowledged):
			writeError(c, http.StatusConflict, "warnings_not_acknowledged", "review and explicitly acknowledge plan warnings before creating a changeset")
		default:
			s.writeServiceError(c, err)
		}
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (s *Server) getChangeSet(c *gin.Context) {
	item, err := s.changesets.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (s *Server) applyChangeSet(c *gin.Context) {
	s.executeChangeSet(c, s.execution.Apply)
}

func (s *Server) confirmChangeSet(c *gin.Context) {
	s.executeChangeSet(c, s.execution.Confirm)
}

func (s *Server) rollbackChangeSet(c *gin.Context) {
	s.executeChangeSet(c, s.execution.Rollback)
}

func (s *Server) executeChangeSet(c *gin.Context, action func(context.Context, string) (domain.ChangeSet, error)) {
	item, err := action(c.Request.Context(), c.Param("id"))
	if err != nil {
		s.writeChangeSetExecutionError(c, item, err)
		return
	}
	c.JSON(http.StatusOK, item)
}
