package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listPortForwards(c *gin.Context) {
	generation, items, err := s.portForwards.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createPortForward(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindPortForwardRequest(c)
	if !ok {
		return
	}
	generation, item, err := s.portForwards.Create(c.Request.Context(), expected, request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "portForward": item})
}

func (s *Server) updatePortForward(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindPortForwardRequest(c)
	if !ok {
		return
	}
	generation, item, err := s.portForwards.Update(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "portForward": item})
}

func (s *Server) deletePortForward(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.portForwards.Delete(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func bindPortForwardRequest(c *gin.Context) (domain.PortForwardRequest, bool) {
	var request domain.PortForwardRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return domain.PortForwardRequest{}, false
	}
	return request, true
}
