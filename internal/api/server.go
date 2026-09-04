package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/security"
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

type changeSetExecutionApplication interface {
	Apply(context.Context, string) (domain.ChangeSet, error)
	Confirm(context.Context, string) (domain.ChangeSet, error)
	Rollback(context.Context, string) (domain.ChangeSet, error)
}

type sessionApplication interface {
	Create(context.Context, string, string) (domain.ManagementSession, security.SessionCredentials, error)
	Authenticate(context.Context, string) (domain.ManagementSession, error)
	ValidateCSRF(domain.ManagementSession, string) error
	KeepAlive(context.Context, string) (domain.ManagementSession, error)
	Revoke(context.Context, string) error
}

type auditApplication interface {
	Record(context.Context, domain.AuditEvent)
	List(context.Context, int) ([]domain.AuditEvent, error)
}

type dockerApplication interface {
	List(context.Context) (domain.DockerInventory, error)
}

type zoneApplication interface {
	List(context.Context) (domain.ZoneOverview, error)
}

type portForwardApplication interface {
	List(context.Context) (int64, []domain.PortForward, error)
	Create(context.Context, int64, domain.PortForwardRequest) (int64, domain.PortForward, error)
	Update(context.Context, int64, string, domain.PortForwardRequest) (int64, domain.PortForward, error)
	Delete(context.Context, int64, string) (int64, error)
}

type Server struct {
	interfaces    interfaceApplication
	network       networkApplication
	changesets    changeSetApplication
	execution     changeSetExecutionApplication
	sessions      sessionApplication
	audit         auditApplication
	docker        dockerApplication
	zones         zoneApplication
	portForwards  portForwardApplication
	secureCookies bool
	logger        *slog.Logger
	web           http.Handler
}

type Option func(*Server)

func WithWebUI(assets fs.FS) Option {
	return func(server *Server) { server.web = newSPAHandler(assets) }
}

func WithSecurity(sessions sessionApplication, audit auditApplication, secureCookies bool) Option {
	return func(server *Server) {
		server.sessions = sessions
		server.audit = audit
		server.secureCookies = secureCookies
	}
}

func WithDocker(docker dockerApplication) Option {
	return func(server *Server) { server.docker = docker }
}

func WithZones(zones zoneApplication) Option {
	return func(server *Server) { server.zones = zones }
}

func WithPortForwards(portForwards portForwardApplication) Option {
	return func(server *Server) { server.portForwards = portForwards }
}

func NewServer(interfaces interfaceApplication, network networkApplication, changesets changeSetApplication, execution changeSetExecutionApplication, logger *slog.Logger, options ...Option) *Server {
	server := &Server{interfaces: interfaces, network: network, changesets: changesets, execution: execution, logger: logger}
	for _, option := range options {
		option(server)
	}
	return server
}

func (s *Server) Handler() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(s.recovery(), s.requestID(), s.securityHeaders(), s.requestLog())

	api := router.Group("/api/v1")
	if s.sessions != nil {
		api.POST("/session", s.createSession)
	}
	protected := api.Group("")
	if s.sessions != nil {
		protected.Use(s.authenticate())
	}
	protected.GET("/status", s.status)
	protected.GET("/config", s.config)
	protected.GET("/interfaces", s.listInterfaces)
	protected.POST("/interfaces/:id/manage", s.manageInterface)
	protected.POST("/interfaces/:id/unmanage", s.unmanageInterface)
	protected.GET("/network/settings", s.getNetworkSettings)
	protected.PUT("/network/settings", s.saveNetworkSettings)
	protected.POST("/changesets/validate", s.validateChangeSet)
	protected.POST("/changesets", s.createChangeSet)
	protected.GET("/changesets/:id", s.getChangeSet)
	protected.POST("/changesets/:id/apply", s.applyChangeSet)
	protected.POST("/changesets/:id/confirm", s.confirmChangeSet)
	protected.POST("/changesets/:id/rollback", s.rollbackChangeSet)
	if s.docker != nil {
		protected.GET("/docker/services", s.listDockerServices)
	}
	if s.zones != nil {
		protected.GET("/zones", s.listZones)
	}
	if s.portForwards != nil {
		protected.GET("/port-forwards", s.listPortForwards)
		protected.POST("/port-forwards", s.createPortForward)
		protected.PUT("/port-forwards/:id", s.updatePortForward)
		protected.DELETE("/port-forwards/:id", s.deletePortForward)
	}
	if s.sessions != nil {
		protected.POST("/session/keepalive", s.keepAliveSession)
		protected.DELETE("/session", s.deleteSession)
		protected.GET("/audit", s.listAuditEvents)
	}

	router.NoRoute(s.notFound)
	router.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "the requested method is not allowed")
	})
	return router
}
