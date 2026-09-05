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
	"routeforge/internal/daemon"
	"routeforge/internal/discovery"
	dockerdiscovery "routeforge/internal/discovery/docker"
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
	bootstrapToken, err := readAdminToken(configuration.adminTokenFile)
	if err != nil {
		return err
	}
	if !configuration.secureCookies && !isLocalListenAddress(configuration.listenAddress) {
		return fmt.Errorf("refusing an insecure management session on non-loopback listen address %q; use HTTPS and -secure-cookies", configuration.listenAddress)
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
	discoverer := discovery.NewSystemDiscoverer()
	auditRecorder := audit.NewRecorder(repository, logger)
	interfaces := service.NewInterfaceService(repository, discoverer, auditRecorder)
	network := service.NewNetworkService(repository, auditRecorder)
	sessions, err := security.NewSessionManager(repository, bootstrapToken, configuration.sessionTTL)
	if err != nil {
		return fmt.Errorf("configure management sessions: %w", err)
	}
	changesets := service.NewChangeSetService(repository, auditRecorder)
	dockerService := service.NewDockerService(dockerdiscovery.NewUnixClient(configuration.dockerSocket, configuration.dockerTimeout))
	zones := service.NewZoneService(interfaces, dockerService)
	portForwards := service.NewPortForwardService(repository, dockerService, auditRecorder)
	participantFactory := linuxbackend.NewParticipantFactory(command.ExecRunner{}, discoverer, linuxbackend.Paths{
		NetworkManagerConnections: configuration.networkManagerConnections,
		SysctlDropIn:              configuration.sysctlDropIn,
		DNSMasqInclude:            configuration.dnsmasqInclude,
		TemporaryDirectory:        configuration.temporaryDirectory,
	}, linuxbackend.WithDockerInventory(dockerService))
	execution := service.NewChangeSetExecutionService(repository, participantFactory, configuration.confirmationTimeout, auditRecorder)
	recoveryScheduler := daemon.NewRecoveryScheduler(execution, configuration.rollbackCheckInterval, logger)
	if err := recoveryScheduler.Start(ctx); err != nil {
		return fmt.Errorf("start ChangeSet recovery: %w", err)
	}

	serverOptions, err := webOptions(configuration.listenAddress, logger)
	if err != nil {
		return err
	}
	serverOptions = append(serverOptions, api.WithSecurity(sessions, auditRecorder, configuration.secureCookies))
	serverOptions = append(serverOptions, api.WithDocker(dockerService))
	serverOptions = append(serverOptions, api.WithZones(zones))
	serverOptions = append(serverOptions, api.WithPortForwards(portForwards))
	server := api.NewServer(interfaces, network, changesets, execution, logger, serverOptions...)
	httpServer := &http.Server{
		Addr:              configuration.listenAddress,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return serve(ctx, httpServer, logger)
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
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.ListenAndServe() }()
	logger.Info("RouteForge API started", "address", server.Addr)
	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve API: %w", err)
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return fmt.Errorf("shut down API: %w", err)
		}
		if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve API: %w", err)
		}
		return nil
	}
}
