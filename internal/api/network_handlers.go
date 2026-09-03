package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) getNetworkSettings(c *gin.Context) {
	config, err := s.network.Get(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(config.Generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": config.Generation, "lan": config.LAN, "dhcp": config.DHCP, "forwarding": config.Forwarding})
}

func (s *Server) saveNetworkSettings(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var settings domain.NetworkSettings
	if err := bindJSON(c, &settings); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, err := s.network.Save(c.Request.Context(), expected, settings)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func (s *Server) validateChangeSet(c *gin.Context) {
	result, err := s.network.Validate(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "validation_unavailable", err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}
