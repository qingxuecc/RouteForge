package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

type config struct {
	listenAddress             string
	databasePath              string
	confirmationTimeout       time.Duration
	rollbackCheckInterval     time.Duration
	networkManagerConnections string
	sysctlDropIn              string
	dnsmasqInclude            string
	temporaryDirectory        string
	adminTokenFile            string
	sessionTTL                time.Duration
	secureCookies             bool
	dockerSocket              string
	dockerTimeout             time.Duration
}

func parseFlags() config {
	var configuration config
	flag.StringVar(&configuration.listenAddress, "listen", "127.0.0.1:8080", "HTTP listen address")
	flag.StringVar(&configuration.databasePath, "database", "routeforge.db", "SQLite database path")
	flag.DurationVar(&configuration.confirmationTimeout, "confirmation-timeout", time.Minute, "time allowed to confirm an applied ChangeSet")
	flag.DurationVar(&configuration.rollbackCheckInterval, "rollback-check-interval", time.Second, "interval for expired ChangeSet rollback checks")
	flag.StringVar(&configuration.networkManagerConnections, "networkmanager-connections", "/etc/NetworkManager/system-connections", "NetworkManager system connection directory")
	flag.StringVar(&configuration.sysctlDropIn, "sysctl-drop-in", "/etc/sysctl.d/90-routeforge.conf", "RouteForge sysctl drop-in path")
	flag.StringVar(&configuration.dnsmasqInclude, "dnsmasq-include", "/etc/dnsmasq.d/routeforge.conf", "RouteForge dnsmasq include path")
	flag.StringVar(&configuration.temporaryDirectory, "temporary-directory", "", "directory for temporary backend validation files")
	flag.StringVar(&configuration.adminTokenFile, "admin-token-file", "", "path to a mode 0600 file containing the admin bootstrap token")
	flag.DurationVar(&configuration.sessionTTL, "session-ttl", 20*time.Second, "management session lifetime without keepalive")
	flag.BoolVar(&configuration.secureCookies, "secure-cookies", false, "mark management cookies Secure (required behind HTTPS)")
	flag.StringVar(&configuration.dockerSocket, "docker-socket", "/var/run/docker.sock", "Docker Engine Unix socket used for read-only discovery")
	flag.DurationVar(&configuration.dockerTimeout, "docker-timeout", 3*time.Second, "timeout for Docker Engine discovery requests")
	flag.Parse()
	return configuration
}

func readAdminToken(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("-admin-token-file is required")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("inspect admin token file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("admin token file must be a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("admin token file permissions must not grant group or other access (use mode 0600)")
	}
	if info.Size() > 4096 {
		return "", fmt.Errorf("admin token file is unexpectedly large")
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read admin token file: %w", err)
	}
	token := strings.TrimSpace(string(contents))
	if len(token) < 32 {
		return "", fmt.Errorf("admin bootstrap token must contain at least 32 characters")
	}
	return token, nil
}

func isLocalListenAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
