//go:build linux && m35integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

func isDNSActiveCommand(args []string) bool {
	return len(args) == 3 && args[0] == "is-active" && args[1] == "--quiet" && args[2] == "dnsmasq"
}

func integrationConfig() domain.ConfigSnapshot {
	settings := domain.DefaultNetworkSettings()
	settings.LAN.PortInterfaceIDs = []string{"lan"}
	settings.DHCP.UpstreamDNS = nil
	return domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{
			{ID: "wan", PermanentMAC: "02:00:00:00:00:01", Purpose: domain.PurposeWAN,
				IPv4: domain.IPv4Config{Method: domain.IPv4Static, CIDR: "192.0.2.2/24", Gateway: "192.0.2.1"}, DefaultRoute: true, MTU: 1500},
			{ID: "lan", PermanentMAC: "02:00:00:00:00:02", Purpose: domain.PurposeLANPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}, MTU: 1500},
		},
		LAN: settings.LAN, DHCP: settings.DHCP, Forwarding: settings.Forwarding,
		PortForwards: []domain.PortForward{{
			ID: "integration-forward", Name: "Integration HTTPS", WANInterfaceID: "wan", Protocol: domain.ProtocolTCP,
			ExternalPort: 8443, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.2", TargetPort: 443,
		}},
	}
}

func integrationRepository(t *testing.T, path string) (*store.SQLiteRepository, func()) {
	t.Helper()
	database, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	sqlDatabase, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	repository := store.NewSQLiteRepository(database)
	if err := repository.Migrate(context.Background()); err != nil {
		_ = sqlDatabase.Close()
		t.Fatal(err)
	}
	return repository, func() {
		if err := sqlDatabase.Close(); err != nil {
			t.Errorf("close integration database: %v", err)
		}
	}
}

func createIntegrationChangeSet(t *testing.T, repository *store.SQLiteRepository, id string, config domain.ConfigSnapshot) {
	t.Helper()
	frozenConfig, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.CreateChangeSet(context.Background(), domain.ChangeSet{
		ID: id, BaseGeneration: config.Generation, State: domain.ChangeSetValidated, Plan: json.RawMessage(`{"valid":true}`),
		Config: frozenConfig, WarningsAcknowledged: true, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
}

func assertHostRestored(t *testing.T, runner *integrationRunner, dnsPath string) {
	t.Helper()
	if len(runner.failures) != 0 {
		t.Fatalf("unconsumed injected failures: %#v", runner.failures)
	}
	output, err := runner.Run(context.Background(), "nmcli", "-t", "--escape", "no", "-f", "NAME", "connection", "show")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if strings.HasPrefix(name, "routeforge:") {
			t.Fatalf("RouteForge NetworkManager profile survived rollback: %q", name)
		}
	}
	output, err = runner.Run(context.Background(), "sysctl", "-n", "net.ipv4.ip_forward")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(output)) != "0" {
		t.Fatalf("ip_forward=%q, want 0 after rollback", strings.TrimSpace(string(output)))
	}
	for _, table := range [][2]string{{"inet", "routeforge_filter"}, {"ip", "routeforge_nat"}} {
		if _, err := runner.Run(context.Background(), "nft", "list", "table", table[0], table[1]); err == nil {
			t.Fatalf("nftables table %s %s survived rollback", table[0], table[1])
		}
	}
	assertForeignNftablesTable(t, runner)
	if _, err := os.Stat(dnsPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dnsmasq include survived rollback: %v", err)
	}
	if err := runner.dnsStatus(); err == nil {
		t.Fatal("dnsmasq test process survived rollback")
	}
}

func assertHostApplied(t *testing.T, runner *integrationRunner, connections, dnsPath string) {
	t.Helper()
	entries, err := os.ReadDir(connections)
	if err != nil {
		t.Fatal(err)
	}
	keyfiles := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(connections, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(content, []byte("routeforge:")) {
			continue
		}
		keyfiles++
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("NetworkManager keyfile %s mode=%#o, want 0600", path, info.Mode().Perm())
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != 0 {
			t.Fatalf("NetworkManager keyfile %s is not owned by namespace root", path)
		}
	}
	if keyfiles != 3 {
		t.Fatalf("RouteForge NetworkManager keyfiles=%d, want 3", keyfiles)
	}
	for _, table := range [][2]string{{"inet", "routeforge_filter"}, {"ip", "routeforge_nat"}} {
		if _, err := runner.Run(context.Background(), "nft", "list", "table", table[0], table[1]); err != nil {
			t.Fatalf("missing applied nftables table %s %s: %v", table[0], table[1], err)
		}
	}
	filterRules, err := runner.Run(context.Background(), "nft", "list", "table", "inet", "routeforge_filter")
	if err != nil || !strings.Contains(string(filterRules), "routeforge:port-forward:integration-forward") {
		t.Fatalf("applied filter table is missing the port-forward exception: %v\n%s", err, filterRules)
	}
	natRules, err := runner.Run(context.Background(), "nft", "list", "table", "ip", "routeforge_nat")
	if err != nil || !strings.Contains(string(natRules), "routeforge:port-forward:integration-forward") || !strings.Contains(string(natRules), "dnat") {
		t.Fatalf("applied NAT table is missing port-forward DNAT: %v\n%s", err, natRules)
	}
	assertForeignNftablesTable(t, runner)
	output, err := runner.Run(context.Background(), "sysctl", "-n", "net.ipv4.ip_forward")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(output)) != "1" {
		t.Fatalf("ip_forward=%q, want 1 while applied", strings.TrimSpace(string(output)))
	}
	if _, err := os.Stat(dnsPath); err != nil {
		t.Fatalf("applied dnsmasq include: %v", err)
	}
	if err := runner.dnsStatus(); err != nil {
		t.Fatalf("applied dnsmasq status: %v", err)
	}
}

func assertForeignNftablesTable(t *testing.T, runner *integrationRunner) {
	t.Helper()
	if _, err := runner.Run(context.Background(), "nft", "list", "table", "ip", "docker"); err != nil {
		t.Fatalf("foreign nftables table was modified: %v", err)
	}
}

func requiredEnvironment(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("required environment variable %s is empty", name)
	}
	return value
}
