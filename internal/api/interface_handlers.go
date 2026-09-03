package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) status(c *gin.Context) {
	snapshot, views, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	missing := 0
	for _, view := range views {
		if view.BindingState == "missing" {
			missing++
		}
	}
	active, err := s.changesets.Active(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "changeset_unavailable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": health(missing), "generation": snapshot.Generation, "interfaces": len(views), "missingBindings": missing, "activeChangeSet": active})
}

func (s *Server) config(c *gin.Context) {
	snapshot, _, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(snapshot.Generation, 10))
	c.JSON(http.StatusOK, snapshot)
}

func (s *Server) listInterfaces(c *gin.Context) {
	snapshot, views, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(snapshot.Generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": snapshot.Generation, "items": views})
}

func (s *Server) manageInterface(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request domain.InterfaceConfigRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.interfaces.Manage(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusAccepted, gin.H{"generation": generation, "interface": item})
}

func (s *Server) unmanageInterface(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.interfaces.Unmanage(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.Status(http.StatusNoContent)
}

func health(missing int) string {
	if missing > 0 {
		return "degraded"
	}
	return "healthy"
}
