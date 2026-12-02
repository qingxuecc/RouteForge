package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"routeforge/internal/domain"
)

func (s *Server) listBridges(c *gin.Context) {
	generation, items, err := s.bridges.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "bridge_discovery_failed", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) adoptBridge(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request domain.BridgeAdoptionRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, segment, err := s.bridges.Adopt(c.Request.Context(), expected, c.Param("ifname"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "segment": segment})
}
