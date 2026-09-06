package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) metricHistory(c *gin.Context) {
	resolution := c.DefaultQuery("resolution", "raw")
	if resolution != "raw" && resolution != "minute" {
		writeError(c, http.StatusBadRequest, "invalid_resolution", "resolution must be raw or minute")
		return
	}
	var since time.Time
	if value := c.Query("since"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_since", "since must use RFC3339")
			return
		}
		since = parsed
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, s.metrics.History(resolution, since))
}

func (s *Server) metricStream(c *gin.Context) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		writeError(c, http.StatusInternalServerError, "stream_unavailable", "streaming is unavailable")
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Header("Connection", "keep-alive")
	channel, unsubscribe := s.metrics.Subscribe()
	defer unsubscribe()
	if latest, exists := s.metrics.Latest(); exists {
		if !writeSSE(c, latest) {
			return
		}
		flusher.Flush()
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case sample, open := <-channel:
			if !open {
				return
			}
			if !writeSSE(c, sample) {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeSSE(c *gin.Context, value any) bool {
	raw, err := json.Marshal(value)
	if err != nil {
		return false
	}
	_, err = fmt.Fprintf(c.Writer, "event: sample\ndata: %s\n\n", raw)
	return err == nil
}
