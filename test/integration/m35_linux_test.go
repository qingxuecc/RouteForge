//go:build linux && m35integration

package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	linuxbackend "routeforge/internal/backend/linux"
	"routeforge/internal/discovery"
	"routeforge/internal/domain"
	"routeforge/internal/service"
)

func TestM35LinuxFaultInjection(t *testing.T) {
	if os.Getenv("ROUTEFORGE_M35_INTEGRATION") != "1" {
		t.Skip("run through scripts/test-m35-integration.sh")
	}
	root := requiredEnvironment(t, "ROUTEFORGE_M35_ROOT")
	connections := requiredEnvironment(t, "ROUTEFORGE_M35_CONNECTIONS")
	sysctlPath := filepath.Join(root, "90-routeforge.conf")
	dnsPath := filepath.Join(root, "routeforge-dnsmasq.conf")
	runner := newIntegrationRunner(t, root, sysctlPath, dnsPath)
	factory := linuxbackend.NewParticipantFactory(runner, discovery.NewSystemDiscoverer(), linuxbackend.Paths{
		NetworkManagerConnections: connections, SysctlDropIn: sysctlPath, DNSMasqInclude: dnsPath, TemporaryDirectory: root,
	})
	config := integrationConfig()
	if _, err := runner.Run(context.Background(), "nft", "add", "table", "ip", "docker"); err != nil {
		t.Fatalf("create foreign nftables ownership sentinel: %v", err)
	}

	t.Run("apply failure restores earlier participants", func(t *testing.T) {
		repository, closeRepository := integrationRepository(t, filepath.Join(root, "apply-failure.db"))
		defer closeRepository()
		createIntegrationChangeSet(t, repository, "apply-failure", config)
		runner.failOnce("nft", func(args []string) bool { return len(args) == 2 && args[0] == "-f" }, "injected nft apply failure")
		execution := service.NewChangeSetExecutionService(repository, factory, time.Second)
		item, err := execution.Apply(context.Background(), "apply-failure")
		if err == nil || item.State != domain.ChangeSetRolledBack {
			t.Fatalf("state=%q error=%v, want rolled_back failure", item.State, err)
		}
		assertHostRestored(t, runner, dnsPath)
	})

	t.Run("health failure restores every participant", func(t *testing.T) {
		repository, closeRepository := integrationRepository(t, filepath.Join(root, "health-failure.db"))
		defer closeRepository()
		createIntegrationChangeSet(t, repository, "health-failure", config)
		runner.failOnce("systemctl", isDNSActiveCommand, "injected dnsmasq health failure")
		execution := service.NewChangeSetExecutionService(repository, factory, time.Second)
		item, err := execution.Apply(context.Background(), "health-failure")
		if err == nil || item.State != domain.ChangeSetRolledBack {
			t.Fatalf("state=%q error=%v, want rolled_back failure", item.State, err)
		}
		assertHostRestored(t, runner, dnsPath)
	})

	t.Run("restart resumes persisted expiry rollback", func(t *testing.T) {
		databasePath := filepath.Join(root, "restart.db")
		repository, closeRepository := integrationRepository(t, databasePath)
		createIntegrationChangeSet(t, repository, "restart", config)
		execution := service.NewChangeSetExecutionService(repository, factory, 100*time.Millisecond)
		pending, err := execution.Apply(context.Background(), "restart")
		if err != nil || pending.State != domain.ChangeSetPendingConfirmation {
			t.Fatalf("state=%q error=%v, want pending_confirmation", pending.State, err)
		}
		assertHostApplied(t, runner, connections, dnsPath)
		closeRepository()
		time.Sleep(150 * time.Millisecond)
		restartedRepository, closeRestarted := integrationRepository(t, databasePath)
		defer closeRestarted()
		restartedExecution := service.NewChangeSetExecutionService(restartedRepository, factory, time.Second)
		if err := restartedExecution.RollbackExpired(context.Background()); err != nil {
			t.Fatal(err)
		}
		item, err := restartedRepository.ChangeSet(context.Background(), "restart")
		if err != nil {
			t.Fatal(err)
		}
		if item.State != domain.ChangeSetRolledBack {
			t.Fatalf("state=%q, want rolled_back", item.State)
		}
		assertHostRestored(t, runner, dnsPath)
	})

	t.Run("rollback failure is durable and remaining restores continue", func(t *testing.T) {
		repository, closeRepository := integrationRepository(t, filepath.Join(root, "rollback-failure.db"))
		defer closeRepository()
		createIntegrationChangeSet(t, repository, "rollback-failure", config)
		runner.failOnce("systemctl", isDNSActiveCommand, "injected dnsmasq health failure")
		runner.failOnce("nmcli", func(args []string) bool { return len(args) == 2 && args[0] == "connection" && args[1] == "reload" }, "injected NetworkManager restore failure")
		execution := service.NewChangeSetExecutionService(repository, factory, time.Second)
		item, err := execution.Apply(context.Background(), "rollback-failure")
		if err == nil || item.State != domain.ChangeSetFailed {
			t.Fatalf("state=%q error=%v, want failed rollback", item.State, err)
		}
		if !strings.Contains(err.Error(), "rollback incomplete") {
			t.Fatalf("error=%q, want rollback failure detail", err)
		}
		assertHostRestored(t, runner, dnsPath)
	})
}
