package api

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"routeforge/internal/domain"
	"strconv"
)

func (s *Server) getIPv6(c *gin.Context) {
	generation, config, err := s.ipv6.Get(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "ipv6": config})
}
func (s *Server) saveIPv6(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var config domain.IPv6Config
	if err := bindJSON(c, &config); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, err := s.ipv6.Save(c.Request.Context(), expected, config)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}
