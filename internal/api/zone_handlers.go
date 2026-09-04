package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) listZones(c *gin.Context) {
	overview, err := s.zones.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusBadGateway, "zone_discovery_failed", "could not resolve the effective Zone policy")
		return
	}
	c.Header("ETag", strconv.FormatInt(overview.Generation, 10))
	c.JSON(http.StatusOK, overview)
}
