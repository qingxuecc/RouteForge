package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) notFound(c *gin.Context) {
	if s.web != nil && (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
		s.web.ServeHTTP(c.Writer, c.Request)
		return
	}
	writeError(c, http.StatusNotFound, "not_found", "the requested endpoint was not found")
}

func (s *Server) securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	}
}

func (s *Server) requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		s.logger.Debug("request", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "duration", time.Since(start))
	}
}

func (s *Server) recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		s.logger.Error("panic while serving request", "method", c.Request.Method, "path", c.Request.URL.Path, "error", recovered)
		writeError(c, http.StatusInternalServerError, "internal_error", "an internal server error occurred")
	})
}
