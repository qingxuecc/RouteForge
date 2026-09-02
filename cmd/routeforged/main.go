package main

import (
	"context"
	"database/sql"
	"flag"
	"log/slog"
	"net/http"
	"os"

	"routeforge/internal/api"
	"routeforge/internal/discovery"
	"routeforge/internal/service"
	"routeforge/internal/store"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	databasePath := flag.String("database", "routeforge.db", "SQLite database path")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	db, err := sql.Open("sqlite", *databasePath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		logger.Error("migrate database", "error", err)
		os.Exit(1)
	}

	interfaces := service.NewInterfaceService(repository, discovery.NewSystemDiscoverer())
	network := service.NewNetworkService(repository)
	changesets := service.NewChangeSetService(repository)
	server := api.NewServer(interfaces, network, changesets, logger)
	logger.Info("RouteForge API started", "address", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		logger.Error("serve API", "error", err)
		os.Exit(1)
	}
}
