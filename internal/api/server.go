package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
)

type interfaceApplication interface {
	List(context.Context) (domain.ConfigSnapshot, []domain.InterfaceView, error)
	Manage(context.Context, int64, string, domain.InterfaceConfigRequest) (int64, domain.ManagedInterface, error)
	Unmanage(context.Context, int64, string) (int64, error)
}

type networkApplication interface {
	Get(context.Context) (domain.ConfigSnapshot, error)
	Save(context.Context, int64, domain.NetworkSettings) (int64, error)
	Validate(context.Context) (planner.Result, error)
}

type changeSetApplication interface {
	Create(context.Context, int64, bool) (domain.ChangeSet, error)
	Get(context.Context, string) (domain.ChangeSet, error)
	Active(context.Context) (*domain.ChangeSet, error)
}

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
