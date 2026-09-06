package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listTrafficRules(c *gin.Context) {
	generation, items, err := s.trafficRules.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}

func (s *Server) createTrafficRule(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindTrafficRuleRequest(c)
	if !ok {
		return
	}
	generation, item, err := s.trafficRules.Create(c.Request.Context(), expected, request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "trafficRule": item})
}

func (s *Server) updateTrafficRule(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	request, ok := bindTrafficRuleRequest(c)
	if !ok {
		return
	}
	generation, item, err := s.trafficRules.Update(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "trafficRule": item})
}

func (s *Server) deleteTrafficRule(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.trafficRules.Delete(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func bindTrafficRuleRequest(c *gin.Context) (domain.TrafficRuleRequest, bool) {
	var request domain.TrafficRuleRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return domain.TrafficRuleRequest{}, false
	}
	return request, true
}
