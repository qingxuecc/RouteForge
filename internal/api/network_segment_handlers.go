package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listNetworkSegments(c *gin.Context) {
	generation, items, err := s.segments.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createNetworkSegment(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	segment, ok := bindNetworkSegment(c)
	if !ok {
		return
	}
	generation, item, err := s.segments.Create(c.Request.Context(), expected, segment)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "segment": item})
}

func (s *Server) updateNetworkSegment(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	segment, ok := bindNetworkSegment(c)
	if !ok {
		return
	}
	generation, item, err := s.segments.Update(c.Request.Context(), expected, c.Param("id"), segment)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "segment": item})
}

func (s *Server) deleteNetworkSegment(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.segments.Delete(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func bindNetworkSegment(c *gin.Context) (domain.NetworkSegment, bool) {
	var segment domain.NetworkSegment
	if err := bindJSON(c, &segment); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return domain.NetworkSegment{}, false
	}
	return segment, true
}
