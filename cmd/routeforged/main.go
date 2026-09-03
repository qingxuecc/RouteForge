package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"

	"routeforge/internal/api"
	"routeforge/internal/discovery"
	"routeforge/internal/service"
	"routeforge/internal/store"
	"routeforge/internal/webui"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	databasePath := flag.String("database", "routeforge.db", "SQLite database path")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	db, err := store.OpenSQLite(*databasePath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	sqlDB, err := db.DB()
	if err != nil {
		logger.Error("access database connection", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		logger.Error("migrate database", "error", err)
		os.Exit(1)
	}

	interfaces := service.NewInterfaceService(repository, discovery.NewSystemDiscoverer())
	network := service.NewNetworkService(repository)
	changesets := service.NewChangeSetService(repository)
	serverOptions := []api.Option{}
	assets, embedded, err := webui.Assets()
	if err != nil {
		logger.Error("load embedded web UI", "error", err)
		os.Exit(1)
	}
	if embedded {
		serverOptions = append(serverOptions, api.WithWebUI(assets))
		logger.Info("embedded web UI enabled", "url", "http://"+*addr)
	}
	server := api.NewServer(interfaces, network, changesets, logger, serverOptions...)
	logger.Info("RouteForge API started", "address", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		logger.Error("serve API", "error", err)
		os.Exit(1)
	}
}
