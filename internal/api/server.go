package api

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/service"
	"routeforge/internal/store"
)

type interfaceApplication interface {
	List(httpContext) (domain.ConfigSnapshot, []domain.InterfaceView, error)
	Manage(httpContext, int64, string, domain.InterfaceConfigRequest) (int64, domain.ManagedInterface, error)
	Unmanage(httpContext, int64, string) (int64, error)
}

type networkApplication interface {
	Get(httpContext) (domain.ConfigSnapshot, error)
	Save(httpContext, int64, domain.NetworkSettings) (int64, error)
	Validate(httpContext) (planner.Result, error)
}

type changeSetApplication interface {
	Create(httpContext, int64, bool) (domain.ChangeSet, error)
	Get(httpContext, string) (domain.ChangeSet, error)
	Active(httpContext) (*domain.ChangeSet, error)
}

// httpContext keeps the handler contract easy to replace in tests while still
// being exactly context.Context at runtime.
type httpContext = context.Context

type Server struct {
	interfaces interfaceApplication
	network    networkApplication
	changesets changeSetApplication
	logger     *slog.Logger
	web        http.Handler
}

type Option func(*Server)

func WithWebUI(assets fs.FS) Option {
	return func(server *Server) { server.web = newSPAHandler(assets) }
}

func NewServer(interfaces interfaceApplication, network networkApplication, changesets changeSetApplication, logger *slog.Logger, options ...Option) *Server {
	server := &Server{interfaces: interfaces, network: network, changesets: changesets, logger: logger}
	for _, option := range options {
		option(server)
	}
	return server
}

func (s *Server) Handler() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(s.recovery(), s.securityHeaders(), s.requestLog())

	api := router.Group("/api/v1")
	api.GET("/status", s.status)
	api.GET("/config", s.config)
	api.GET("/interfaces", s.listInterfaces)
	api.POST("/interfaces/:id/manage", s.manageInterface)
	api.POST("/interfaces/:id/unmanage", s.unmanageInterface)
	api.GET("/network/settings", s.getNetworkSettings)
	api.PUT("/network/settings", s.saveNetworkSettings)
	api.POST("/changesets/validate", s.validateChangeSet)
	api.POST("/changesets", s.createChangeSet)
	api.GET("/changesets/:id", s.getChangeSet)

	router.NoRoute(s.notFound)
	router.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "the requested method is not allowed")
	})
	return router
}

func (s *Server) createChangeSet(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request struct {
		AcknowledgeWarnings bool `json:"acknowledgeWarnings"`
	}
	if err := bindJSON(c, &request); err != nil && !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	item, err := s.changesets.Create(c.Request.Context(), expected, request.AcknowledgeWarnings)
	if err != nil {
		if errors.Is(err, service.ErrPlanInvalid) {
			writeError(c, http.StatusUnprocessableEntity, "plan_invalid", "validate and correct the configuration before creating a changeset")
			return
		}
		if errors.Is(err, service.ErrWarningsNotAcknowledged) {
			writeError(c, http.StatusConflict, "warnings_not_acknowledged", "review and explicitly acknowledge plan warnings before creating a changeset")
			return
		}
		s.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (s *Server) getChangeSet(c *gin.Context) {
	item, err := s.changesets.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (s *Server) getNetworkSettings(c *gin.Context) {
	config, err := s.network.Get(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(config.Generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": config.Generation, "lan": config.LAN, "dhcp": config.DHCP, "forwarding": config.Forwarding})
}

func (s *Server) saveNetworkSettings(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var settings domain.NetworkSettings
	if err := bindJSON(c, &settings); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, err := s.network.Save(c.Request.Context(), expected, settings)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": generation})
}

func (s *Server) validateChangeSet(c *gin.Context) {
	result, err := s.network.Validate(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "validation_unavailable", err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Server) status(c *gin.Context) {
	snapshot, views, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	missing := 0
	for _, view := range views {
		if view.BindingState == "missing" {
			missing++
		}
	}
	active, err := s.changesets.Active(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "changeset_unavailable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": health(missing), "generation": snapshot.Generation, "interfaces": len(views), "missingBindings": missing, "activeChangeSet": active})
}

func (s *Server) config(c *gin.Context) {
	snapshot, _, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "config_unavailable", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(snapshot.Generation, 10))
	c.JSON(http.StatusOK, snapshot)
}

func (s *Server) listInterfaces(c *gin.Context) {
	snapshot, views, err := s.interfaces.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "discovery_failed", err.Error())
		return
	}
	c.Header("ETag", strconv.FormatInt(snapshot.Generation, 10))
	c.JSON(http.StatusOK, gin.H{"generation": snapshot.Generation, "items": views})
}

func (s *Server) manageInterface(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	var request domain.InterfaceConfigRequest
	if err := bindJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	generation, item, err := s.interfaces.Manage(c.Request.Context(), expected, c.Param("id"), request)
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.JSON(http.StatusAccepted, gin.H{"generation": generation, "interface": item})
}

func (s *Server) unmanageInterface(c *gin.Context) {
	expected, ok := ifMatch(c)
	if !ok {
		return
	}
	generation, err := s.interfaces.Unmanage(c.Request.Context(), expected, c.Param("id"))
	if err != nil {
		s.writeServiceError(c, err)
		return
	}
	c.Header("ETag", strconv.FormatInt(generation, 10))
	c.Status(http.StatusNoContent)
}

func (s *Server) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrGenerationConflict):
		writeError(c, http.StatusConflict, "generation_conflict", "the configuration was modified; refresh before trying again")
	case errors.Is(err, store.ErrActiveChangeSet):
		writeError(c, http.StatusConflict, "changeset_active", "configuration editing is locked while a changeset is active")
	case errors.Is(err, store.ErrChangeSetStateConflict):
		writeError(c, http.StatusConflict, "changeset_state_conflict", "the changeset state changed; refresh before trying again")
	case errors.Is(err, store.ErrConfirmationExpired):
		writeError(c, http.StatusConflict, "confirmation_expired", "the confirmation deadline expired and the changeset must be rolled back")
	case errors.Is(err, store.ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "the requested resource was not found")
	default:
		writeError(c, http.StatusUnprocessableEntity, "validation_failed", err.Error())
	}
}

func bindJSON(c *gin.Context, value any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	return c.ShouldBindJSON(value)
}

func ifMatch(c *gin.Context) (int64, bool) {
	value := strings.Trim(c.GetHeader("If-Match"), `"`)
	generation, err := strconv.ParseInt(value, 10, 64)
	if err != nil || generation < 0 {
		writeError(c, http.StatusPreconditionRequired, "if_match_required", "a non-negative If-Match generation is required")
		return 0, false
	}
	return generation, true
}

func health(missing int) string {
	if missing > 0 {
		return "degraded"
	}
	return "healthy"
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}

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
		s.logger.Debug("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration", time.Since(start),
		)
	}
}

func (s *Server) recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		s.logger.Error("panic while serving request", "method", c.Request.Method, "path", c.Request.URL.Path, "error", recovered)
		writeError(c, http.StatusInternalServerError, "internal_error", "an internal server error occurred")
	})
}
