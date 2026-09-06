package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listWANGroups(c *gin.Context) {
	generation, items, err := s.routing.ListGroups(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createWANGroup(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.WANGroup
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.routing.CreateGroup(c.Request.Context(), expected, item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "wanGroup": item})
}

func (s *Server) updateWANGroup(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.WANGroup
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.routing.UpdateGroup(c.Request.Context(), expected, c.Param("id"), item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "wanGroup": item})
}

func (s *Server) deleteWANGroup(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.routing.DeleteGroup(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func (s *Server) listRoutingPolicies(c *gin.Context) {
	generation, items, err := s.routing.ListPolicies(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createRoutingPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.RoutingPolicy
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.routing.CreatePolicy(c.Request.Context(), expected, item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "policy": item})
}

func (s *Server) updateRoutingPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.RoutingPolicy
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.routing.UpdatePolicy(c.Request.Context(), expected, c.Param("id"), item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "policy": item})
}

func (s *Server) deleteRoutingPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.routing.DeletePolicy(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}
