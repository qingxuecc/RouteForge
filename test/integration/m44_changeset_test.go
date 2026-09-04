//go:build linux && m44integration

package integration_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"routeforge/internal/backend/command"
	"routeforge/internal/backend/nftables"
	dockerdiscovery "routeforge/internal/discovery/docker"
	"routeforge/internal/domain"
	"routeforge/internal/planner"
	"routeforge/internal/service"
	"routeforge/internal/store"
	"routeforge/internal/transaction"
)

// The fixture owns preconfigured LAN/WAN links; only the real firewall
// participant is exercised here. Full Linux participant recovery is covered by
// M3.5. Every RouteForge rule change still traverses the production coordinator.
type m44FirewallFactory struct {
	docker *service.DockerService
	root   string
}

func (f m44FirewallFactory) Build(ctx context.Context, config domain.ConfigSnapshot) ([]transaction.Participant, error) {
	inventory, err := f.docker.List(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := nftables.Render(nftables.RenderInput{LAN: config.LAN, WANInterfaceID: "wan", WANIfName: "wan0", Docker: inventory, PortForwards: config.PortForwards})
	if err != nil {
		return nil, err
	}
	return []transaction.Participant{nftables.NewParticipant(command.ExecRunner{}, f.root, rules)}, nil
}

func (f m44FirewallFactory) BuildForRestore(context.Context) ([]transaction.Participant, error) {
	return []transaction.Participant{nftables.NewParticipant(command.ExecRunner{}, f.root, "")}, nil
}

type m44Changes struct {
	t          *testing.T
	repository *store.SQLiteRepository
	execution  *service.ChangeSetExecutionService
	docker     *service.DockerService
}

func newM44Changes(t *testing.T, lab *dockerLab) *m44Changes {
	db, err := store.OpenSQLite(filepath.Join(lab.root, "routeforge.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	docker := service.NewDockerService(dockerdiscovery.NewUnixClient(lab.socket, time.Second))
	factory := m44FirewallFactory{docker: docker, root: lab.root}
	return &m44Changes{t: t, repository: repository, docker: docker, execution: service.NewChangeSetExecutionService(repository, factory, time.Minute)}
}

func (c *m44Changes) freeze(config domain.ConfigSnapshot) string {
	c.t.Helper()
	plan := planner.ValidateAndPlan(config)
	if !plan.Valid {
		c.t.Fatalf("invalid fixture plan: %+v", plan.Diagnostics)
	}
	configJSON, err := json.Marshal(config)
	if err != nil {
		c.t.Fatal(err)
	}
	planJSON, err := json.Marshal(plan)
	if err != nil {
		c.t.Fatal(err)
	}
	id := uuid.NewString()
	if err := c.repository.CreateChangeSet(context.Background(), domain.ChangeSet{
		ID: id, BaseGeneration: 0, State: domain.ChangeSetValidated, Config: configJSON, Plan: planJSON,
		WarningsAcknowledged: true, CreatedAt: time.Now().UTC(),
	}); err != nil {
		c.t.Fatal(err)
	}
	return id
}

func (c *m44Changes) apply(config domain.ConfigSnapshot, confirm bool) string {
	c.t.Helper()
	id := c.freeze(config)
	item, err := c.execution.Apply(context.Background(), id)
	if err != nil || item.State != domain.ChangeSetPendingConfirmation {
		c.t.Fatalf("apply state=%s: %v", item.State, err)
	}
	if confirm {
		if _, err := c.execution.Confirm(context.Background(), id); err != nil {
			c.t.Fatal(err)
		}
	}
	return id
}

func m44Config() domain.ConfigSnapshot {
	settings := domain.DefaultNetworkSettings()
	return domain.ConfigSnapshot{
		Interfaces: []domain.ManagedInterface{{ID: "wan", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}, DefaultRoute: true}},
		LAN:        settings.LAN, DHCP: settings.DHCP, Forwarding: domain.IPv4Forwarding{Enabled: true},
	}
}
