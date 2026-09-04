package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) listDockerServices(c *gin.Context) {
	inventory, err := s.docker.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusBadGateway, "docker_discovery_failed", "Docker Engine returned an invalid discovery response")
		return
	}
	c.JSON(http.StatusOK, inventory)
}
