package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"routeforge/internal/api"
	"routeforge/internal/audit"
	"routeforge/internal/backend/command"
	linuxbackend "routeforge/internal/backend/linux"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/daemon"
	"routeforge/internal/discovery"
	dockerdiscovery "routeforge/internal/discovery/docker"
	metricspkg "routeforge/internal/metrics"
	"routeforge/internal/processlock"
	"routeforge/internal/security"
	"routeforge/internal/service"
	"routeforge/internal/store"
	"routeforge/internal/webui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "preflight" {
		if err := runPreflight(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "maintenance" {
		if err := runMaintenance(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-version" {
		fmt.Println("routeforged", version)
		return
	}
	configuration := parseFlags()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	runtimeContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(runtimeContext, configuration, logger); err != nil {
		logger.Error("RouteForge stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, configuration config, logger *slog.Logger) error {
	if !configuration.secureCookies && !isLocalListenAddress(configuration.listenAddress) {
		return fmt.Errorf("refusing an insecure management session on non-loopback listen address %q; use HTTPS and -secure-cookies", configuration.listenAddress)
	}
	if configuration.metricsListenAddress != "" && !isLocalListenAddress(configuration.metricsListenAddress) {
		return fmt.Errorf("refusing non-loopback Prometheus listen address %q", configuration.metricsListenAddress)
	}
	lock, err := processlock.Acquire(configuration.databasePath)
	if err != nil {
		return err
	}
	defer lock.Close()
	database, err := store.OpenSQLite(configuration.databasePath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	sqlDatabase, err := database.DB()
	if err != nil {
		return fmt.Errorf("access database connection: %w", err)
	}
	defer sqlDatabase.Close()

	repository := store.NewSQLiteRepository(database)
	if err := repository.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	masterKey, err := security.LoadOrCreateMasterKey(configuration.secretKeyPath)
	if err != nil {
		return fmt.Errorf("load network secret key: %w", err)
	}
	secretStore, err := security.NewSecretStore(masterKey)
	if err != nil {
		return fmt.Errorf("configure network secret store: %w", err)
	}
	keyIDs, err := repository.NetworkSecretKeyIDs(ctx)
	if err != nil {
		return fmt.Errorf("inspect encrypted network secrets: %w", err)
	}
	for _, keyID := range keyIDs {
		if keyID != secretStore.KeyID() {
			return fmt.Errorf("network secrets require master key %s; configured key is %s", keyID, secretStore.KeyID())
		}
	}
	discoverer := discovery.NewSystemDiscoverer()
	auditRecorder := audit.NewRecorder(repository, logger)
	interfaces := service.NewInterfaceService(repository, discoverer, auditRecorder)
	network := service.NewNetworkService(repository, auditRecorder)
	sessions, err := security.NewIdentityManager(repository, configuration.sessionTTL, configuration.absoluteSessionTTL)
	if err != nil {
		return fmt.Errorf("configure management sessions: %w", err)
	}
	sourcePolicy, err := security.NewSourcePolicy(splitCSV(configuration.setupTrustedCIDRs), splitCSV(configuration.trustedProxyCIDRs))
	if err != nil {
		return fmt.Errorf("configure client source policy: %w", err)
	}
	changesets := service.NewChangeSetService(repository, auditRecorder)
	dockerService := service.NewDockerService(dockerdiscovery.NewUnixClient(configuration.dockerSocket, configuration.dockerTimeout))
	zones := service.NewZoneService(interfaces, dockerService)
	portForwards := service.NewPortForwardService(repository, dockerService, auditRecorder)
	trafficRules := service.NewTrafficRuleService(repository, auditRecorder)
	bridgeInspector := networkmanager.NewBridgeInspector(command.ExecRunner{}, discoverer, "/sys/class/net", configuration.networkManagerConnections)
	bridges := service.NewBridgeService(repository, bridgeInspector, auditRecorder)
	segments := service.NewNetworkSegmentServiceWithBridgeGuard(repository, bridges, auditRecorder)
	wireGuard := service.NewWireGuardService(repository, secretStore, auditRecorder)
	ipv6 := service.NewIPv6Service(repository, auditRecorder)
	uplinks := service.NewUplinkService(repository, secretStore, auditRecorder)
	routing := service.NewRoutingService(repository, auditRecorder)
	qos := service.NewQoSService(repository, auditRecorder)
	wanController := daemon.NewWANController(repository, discoverer, command.ExecRunner{}, auditRecorder, configuration.temporaryDirectory, logger)
	ipv6Controller := daemon.NewIPv6Controller(repository, discoverer, command.ExecRunner{}, auditRecorder, configuration.temporaryDirectory, logger)
	metricService := metricspkg.NewService(metricspkg.NewSystemSampler(command.ExecRunner{}, repository, wanController))
	participantFactory := linuxbackend.NewParticipantFactory(command.ExecRunner{}, discoverer, linuxbackend.Paths{
		NetworkManagerConnections: configuration.networkManagerConnections,
		SysctlDropIn:              configuration.sysctlDropIn,
		DNSMasqInclude:            configuration.dnsmasqInclude,
		TemporaryDirectory:        configuration.temporaryDirectory,
	}, linuxbackend.WithDockerInventory(dockerService), linuxbackend.WithNetworkSecrets(repository, secretStore))
	execution := service.NewChangeSetExecutionService(repository, participantFactory, configuration.confirmationTimeout, auditRecorder)
	recoveryScheduler := daemon.NewRecoveryScheduler(execution, configuration.rollbackCheckInterval, logger)
	if err := recoveryScheduler.Start(ctx); err != nil {
		return fmt.Errorf("start ChangeSet recovery: %w", err)
	}
	if err := wanController.Start(ctx); err != nil {
		return fmt.Errorf("start WAN health controller: %w", err)
	}
	if err := ipv6Controller.Start(ctx); err != nil {
		return fmt.Errorf("start IPv6 prefix controller: %w", err)
	}
	metricService.Start(ctx)

	serverOptions, err := webOptions(configuration.listenAddress, logger)
	if err != nil {
		return err
	}
	serverOptions = append(serverOptions, api.WithSecurity(sessions, auditRecorder, configuration.secureCookies))
	serverOptions = append(serverOptions, api.WithSourcePolicy(sourcePolicy))
	serverOptions = append(serverOptions, api.WithDocker(dockerService))
	serverOptions = append(serverOptions, api.WithZones(zones))
	serverOptions = append(serverOptions, api.WithPortForwards(portForwards))
	serverOptions = append(serverOptions, api.WithTrafficRules(trafficRules))
	serverOptions = append(serverOptions, api.WithNetworkSegments(segments))
	serverOptions = append(serverOptions, api.WithBridges(bridges))
	serverOptions = append(serverOptions, api.WithWireGuard(wireGuard))
	serverOptions = append(serverOptions, api.WithIPv6(ipv6))
	serverOptions = append(serverOptions, api.WithUplinks(uplinks))
	serverOptions = append(serverOptions, api.WithRouting(routing))
	serverOptions = append(serverOptions, api.WithQoS(qos))
	serverOptions = append(serverOptions, api.WithMetrics(metricService))
	server := api.NewServer(interfaces, network, changesets, execution, logger, serverOptions...)
	httpServer := &http.Server{
		Addr:              configuration.listenAddress,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	servers := []*http.Server{httpServer}
	if configuration.metricsListenAddress != "" {
		servers = append(servers, &http.Server{
			Addr: configuration.metricsListenAddress, Handler: metricService.PrometheusHandler(), ReadHeaderTimeout: 5 * time.Second,
		})
	}
	return serveAll(ctx, servers, logger)
}

func webOptions(listenAddress string, logger *slog.Logger) ([]api.Option, error) {
	assets, embedded, err := webui.Assets()
	if err != nil {
		return nil, fmt.Errorf("load embedded web UI: %w", err)
	}
	if !embedded {
		return nil, nil
	}
	logger.Info("embedded web UI enabled", "url", "http://"+listenAddress)
	return []api.Option{api.WithWebUI(assets)}, nil
}

func serve(ctx context.Context, server *http.Server, logger *slog.Logger) error {
	return serveAll(ctx, []*http.Server{server}, logger)
}

func serveAll(ctx context.Context, servers []*http.Server, logger *slog.Logger) error {
	if len(servers) == 0 {
		return fmt.Errorf("at least one HTTP listener is required")
	}
	serverErrors := make(chan error, len(servers))
	for _, server := range servers {
		current := server
		go func() { serverErrors <- current.ListenAndServe() }()
		logger.Info("RouteForge listener started", "address", current.Addr)
	}
	var serveErr error
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			serveErr = fmt.Errorf("serve API: %w", err)
		}
	case <-ctx.Done():
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	shutdownErrors := []error{serveErr}
	for _, server := range servers {
		if err := server.Shutdown(shutdownContext); err != nil {
			shutdownErrors = append(shutdownErrors, err)
		}
	}
	return errors.Join(shutdownErrors...)
}
