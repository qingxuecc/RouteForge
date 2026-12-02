package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"routeforge/internal/domain"
	metricspkg "routeforge/internal/metrics"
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
	SetupStatus(context.Context) (bool, error)
	Setup(context.Context, string, string, string) (domain.AdminAccount, error)
	Create(context.Context, string, string, string) (domain.ManagementSession, security.SessionCredentials, error)
	Authenticate(context.Context, string) (domain.ManagementSession, error)
	ValidateCSRF(domain.ManagementSession, string) error
	KeepAlive(context.Context, string) (domain.ManagementSession, error)
	Revoke(context.Context, string) error
	ChangePassword(context.Context, string, string) error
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

type trafficRuleApplication interface {
	List(context.Context) (int64, []domain.TrafficRule, error)
	Create(context.Context, int64, domain.TrafficRuleRequest) (int64, domain.TrafficRule, error)
	Update(context.Context, int64, string, domain.TrafficRuleRequest) (int64, domain.TrafficRule, error)
	Delete(context.Context, int64, string) (int64, error)
}

type networkSegmentApplication interface {
	List(context.Context) (int64, []domain.NetworkSegment, error)
	Create(context.Context, int64, domain.NetworkSegment) (int64, domain.NetworkSegment, error)
	Update(context.Context, int64, string, domain.NetworkSegment) (int64, domain.NetworkSegment, error)
	Delete(context.Context, int64, string) (int64, error)
}

type bridgeApplication interface {
	List(context.Context) (int64, []domain.BridgeCandidate, error)
	Adopt(context.Context, int64, string, domain.BridgeAdoptionRequest) (int64, domain.NetworkSegment, error)
}

type wireGuardApplication interface {
	List(context.Context) (int64, []domain.WireGuardTunnel, error)
	Create(context.Context, int64, domain.WireGuardTunnelRequest) (int64, domain.WireGuardTunnel, error)
	Update(context.Context, int64, string, domain.WireGuardTunnelRequest) (int64, domain.WireGuardTunnel, error)
	Delete(context.Context, int64, string) (int64, error)
	GenerateClient(context.Context, int64, string, domain.WireGuardClientRequest) (int64, domain.WireGuardClientConfig, error)
}
type ipv6Application interface {
	Get(context.Context) (int64, domain.IPv6Config, error)
	Save(context.Context, int64, domain.IPv6Config) (int64, error)
}

type uplinkApplication interface {
	List(context.Context) (int64, []domain.Uplink, error)
	Create(context.Context, int64, domain.UplinkRequest) (int64, domain.Uplink, error)
	Update(context.Context, int64, string, domain.UplinkRequest) (int64, domain.Uplink, error)
	Delete(context.Context, int64, string) (int64, error)
}

type routingApplication interface {
	ListGroups(context.Context) (int64, []domain.WANGroup, error)
	CreateGroup(context.Context, int64, domain.WANGroup) (int64, domain.WANGroup, error)
	UpdateGroup(context.Context, int64, string, domain.WANGroup) (int64, domain.WANGroup, error)
	DeleteGroup(context.Context, int64, string) (int64, error)
	ListPolicies(context.Context) (int64, []domain.RoutingPolicy, error)
	CreatePolicy(context.Context, int64, domain.RoutingPolicy) (int64, domain.RoutingPolicy, error)
	UpdatePolicy(context.Context, int64, string, domain.RoutingPolicy) (int64, domain.RoutingPolicy, error)
	DeletePolicy(context.Context, int64, string) (int64, error)
}

type qosApplication interface {
	List(context.Context) (int64, []domain.QoSPolicy, error)
	Create(context.Context, int64, domain.QoSPolicy) (int64, domain.QoSPolicy, error)
	Update(context.Context, int64, string, domain.QoSPolicy) (int64, domain.QoSPolicy, error)
	Delete(context.Context, int64, string) (int64, error)
}

type metricsApplication interface {
	History(string, time.Time) metricspkg.History
	Latest() (metricspkg.Sample, bool)
	Subscribe() (<-chan metricspkg.Sample, func())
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
	trafficRules  trafficRuleApplication
	segments      networkSegmentApplication
	bridges       bridgeApplication
	wireGuard     wireGuardApplication
	ipv6          ipv6Application
	uplinks       uplinkApplication
	routing       routingApplication
	qos           qosApplication
	metrics       metricsApplication
	secureCookies bool
	sourcePolicy  security.SourcePolicy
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

func WithSourcePolicy(policy security.SourcePolicy) Option {
	return func(server *Server) { server.sourcePolicy = policy }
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

func WithTrafficRules(trafficRules trafficRuleApplication) Option {
	return func(server *Server) { server.trafficRules = trafficRules }
}

func WithNetworkSegments(segments networkSegmentApplication) Option {
	return func(server *Server) { server.segments = segments }
}

func WithBridges(bridges bridgeApplication) Option {
	return func(server *Server) { server.bridges = bridges }
}

func WithWireGuard(wireGuard wireGuardApplication) Option {
	return func(server *Server) { server.wireGuard = wireGuard }
}
func WithIPv6(ipv6 ipv6Application) Option { return func(server *Server) { server.ipv6 = ipv6 } }
func WithUplinks(uplinks uplinkApplication) Option {
	return func(server *Server) { server.uplinks = uplinks }
}
func WithRouting(routing routingApplication) Option {
	return func(server *Server) { server.routing = routing }
}
func WithQoS(qos qosApplication) Option { return func(server *Server) { server.qos = qos } }
func WithMetrics(metrics metricsApplication) Option {
	return func(server *Server) { server.metrics = metrics }
}

func NewServer(interfaces interfaceApplication, network networkApplication, changesets changeSetApplication, execution changeSetExecutionApplication, logger *slog.Logger, options ...Option) *Server {
	server := &Server{interfaces: interfaces, network: network, changesets: changesets, execution: execution, logger: logger, sourcePolicy: security.DefaultSourcePolicy()}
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
		api.GET("/setup/status", s.setupStatus)
		api.POST("/setup", s.setupAdmin)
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
	if s.segments != nil {
		protected.GET("/network/segments", s.listNetworkSegments)
		protected.POST("/network/segments", s.createNetworkSegment)
		protected.PUT("/network/segments/:id", s.updateNetworkSegment)
		protected.DELETE("/network/segments/:id", s.deleteNetworkSegment)
	}
	if s.bridges != nil {
		protected.GET("/network/bridges", s.listBridges)
		protected.POST("/network/bridges/:ifname/adopt", s.adoptBridge)
	}
	if s.wireGuard != nil {
		protected.GET("/wireguard/tunnels", s.listWireGuardTunnels)
		protected.POST("/wireguard/tunnels", s.createWireGuardTunnel)
		protected.PUT("/wireguard/tunnels/:id", s.updateWireGuardTunnel)
		protected.DELETE("/wireguard/tunnels/:id", s.deleteWireGuardTunnel)
		protected.POST("/wireguard/tunnels/:id/clients", s.generateWireGuardClient)
	}
	if s.ipv6 != nil {
		protected.GET("/network/ipv6", s.getIPv6)
		protected.PUT("/network/ipv6", s.saveIPv6)
	}
	if s.uplinks != nil {
		protected.GET("/uplinks", s.listUplinks)
		protected.POST("/uplinks", s.createUplink)
		protected.PUT("/uplinks/:id", s.updateUplink)
		protected.DELETE("/uplinks/:id", s.deleteUplink)
	}
	if s.routing != nil {
		protected.GET("/routing/wan-groups", s.listWANGroups)
		protected.POST("/routing/wan-groups", s.createWANGroup)
		protected.PUT("/routing/wan-groups/:id", s.updateWANGroup)
		protected.DELETE("/routing/wan-groups/:id", s.deleteWANGroup)
		protected.GET("/routing/policies", s.listRoutingPolicies)
		protected.POST("/routing/policies", s.createRoutingPolicy)
		protected.PUT("/routing/policies/:id", s.updateRoutingPolicy)
		protected.DELETE("/routing/policies/:id", s.deleteRoutingPolicy)
	}
	if s.qos != nil {
		protected.GET("/qos/policies", s.listQoSPolicies)
		protected.POST("/qos/policies", s.createQoSPolicy)
		protected.PUT("/qos/policies/:id", s.updateQoSPolicy)
		protected.DELETE("/qos/policies/:id", s.deleteQoSPolicy)
	}
	if s.metrics != nil {
		protected.GET("/metrics/history", s.metricHistory)
		protected.GET("/metrics/stream", s.metricStream)
	}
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
	if s.trafficRules != nil {
		protected.GET("/firewall/rules", s.listTrafficRules)
		protected.POST("/firewall/rules", s.createTrafficRule)
		protected.PUT("/firewall/rules/:id", s.updateTrafficRule)
		protected.DELETE("/firewall/rules/:id", s.deleteTrafficRule)
	}
	if s.sessions != nil {
		protected.POST("/session/keepalive", s.keepAliveSession)
		protected.DELETE("/session", s.deleteSession)
		protected.PUT("/account/password", s.changePassword)
		protected.GET("/audit", s.listAuditEvents)
	}

	router.NoRoute(s.notFound)
	router.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "the requested method is not allowed")
	})
	return router
}
