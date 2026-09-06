package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
)

func (s *Server) listQoSPolicies(c *gin.Context) {
	generation, items, err := s.qos.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "items": items})
}
func (s *Server) createQoSPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.QoSPolicy
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.qos.Create(c.Request.Context(), expected, item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusCreated, gin.H{"generation": generation, "policy": item})
}
func (s *Server) updateQoSPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var item domain.QoSPolicy
	if err := bindJSON(c, &item); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.qos.Update(c.Request.Context(), expected, c.Param("id"), item)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation, "policy": item})
}
func (s *Server) deleteQoSPolicy(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.qos.Delete(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}
