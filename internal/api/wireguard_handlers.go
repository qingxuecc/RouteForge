package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listWireGuardTunnels(c *gin.Context) {
	generation, items, err := s.wireGuard.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createWireGuardTunnel(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindWireGuardRequest(c)
	if !ok {
		return
	}
	generation, tunnel, err := s.wireGuard.Create(c.Request.Context(), expected, request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "tunnel": tunnel})
}

func (s *Server) updateWireGuardTunnel(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindWireGuardRequest(c)
	if !ok {
		return
	}
	generation, tunnel, err := s.wireGuard.Update(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "tunnel": tunnel})
}

func (s *Server) deleteWireGuardTunnel(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.wireGuard.Delete(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func bindWireGuardRequest(c *gin.Context) (domain.WireGuardTunnelRequest, bool) {
	var request domain.WireGuardTunnelRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return request, false
	}
	return request, true
}

func (s *Server) generateWireGuardClient(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request domain.WireGuardClientRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, config, err := s.wireGuard.GenerateClient(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "client": config})
}
