//go:build linux && m44integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"routeforge/internal/domain"
)

func TestM44DockerLifecycle(t *testing.T) {
	if os.Getenv("ROUTEFORGE_M44_INTEGRATION") != "1" {
		t.Skip("run scripts/test-m44-integration.sh")
	}
	backend := os.Getenv("ROUTEFORGE_M44_BACKEND")
	parentNamespace := os.Getenv("ROUTEFORGE_M44_PARENT_NETNS")
	currentNamespace, err := os.Readlink("/proc/self/ns/net")
	if err != nil || parentNamespace == "" || currentNamespace == parentNamespace || os.Geteuid() != 0 || (backend != "iptables" && backend != "nftables") {
		t.Fatal("invalid isolated test environment")
	}
	lab := newDockerLab(t, backend)
	changes := newM44Changes(t, lab)
	run := func(name string, test func(*testing.T)) {
		t.Run(name, func(sub *testing.T) {
			lab.t, changes.t = sub, sub
			defer func() { lab.t, changes.t = t, t }()
			test(sub)
		})
	}
	config := m44Config()
	t.Logf("Docker %s, firewall backend %s", lab.docker("version", "--format", "{{.Server.Version}}"), backend)
	lab.stop()
	changes.apply(config, true)
	baseline := lab.ownedRules()
	lab.start()

	run("new custom bridge protected without reapply", func(t *testing.T) {
		lab.createNetworkAndServices()
		if got := lab.ownedRules(); got != baseline {
			t.Fatal("Docker changed RouteForge-owned rules")
		}
		lab.assertMatrix(false)
	})
	if t.Failed() {
		return
	}

	for i, protocol := range []domain.TransportProtocol{domain.ProtocolTCP, domain.ProtocolUDP} {
		config.PortForwards = append(config.PortForwards,
			domain.PortForward{ID: "docker-" + string(protocol), Name: "Docker service", WANInterfaceID: "wan", Protocol: protocol, ExternalPort: 18080, TargetZone: domain.ZoneDocker, TargetIP: fmt.Sprintf("172.30.0.%d", i+2), TargetPort: 8080},
			domain.PortForward{ID: "lan-" + string(protocol), Name: "LAN service", WANInterfaceID: "wan", Protocol: protocol, ExternalPort: 18443, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.2", TargetPort: 8080})
	}
	run("explicit forwarding and ownership", func(t *testing.T) {
		before := lab.dockerRules()
		foreign := lab.run("nft", "list", "table", "ip", "m44_foreign_nat")
		changes.apply(config, true)
		if lab.dockerRules() != before {
			t.Fatal("RouteForge changed Docker-owned rules")
		}
		if lab.run("nft", "list", "table", "ip", "m44_foreign_nat") != foreign {
			t.Fatal("RouteForge changed the foreign DNAT table")
		}
		lab.assertMatrix(true)
	})
	if t.Failed() {
		return
	}

	run("daemon restart preserves policy", func(t *testing.T) {
		before := lab.ownedRules()
		lab.stop()
		inventory, err := changes.docker.List(context.Background())
		if err != nil || inventory.Available {
			t.Fatalf("stopped inventory available=%t err=%v", inventory.Available, err)
		}
		if lab.ownedRules() != before {
			t.Fatal("daemon stop changed owned rules")
		}
		lab.start()
		if lab.ownedRules() != before {
			t.Fatal("daemon restart changed owned rules")
		}
		lab.assertMatrix(true)
	})
	if t.Failed() {
		return
	}

	run("removed target rejects apply but allows durable rollback", func(t *testing.T) {
		id := changes.apply(config, false)
		before := lab.ownedRules()
		lab.docker("rm", "-f", "service-tcp", "service-udp")
		lab.docker("network", "rm", "m44-network")
		inventory, err := changes.docker.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, network := range inventory.Networks {
			if network.Name == "m44-network" {
				t.Fatal("deleted network remains in discovery")
			}
		}
		lab.stop()
		item, err := changes.execution.Rollback(context.Background(), id)
		if err != nil || item.State != domain.ChangeSetRolledBack {
			t.Fatalf("rollback state=%s err=%v", item.State, err)
		}
		if lab.ownedRules() != before {
			t.Fatal("durable rollback did not restore exact rules")
		}
		lab.start()
		failed, err := changes.execution.Apply(context.Background(), changes.freeze(config))
		if err == nil || failed.State != domain.ChangeSetFailed {
			t.Fatalf("stale target apply state=%s err=%v", failed.State, err)
		}
		if lab.ownedRules() != before {
			t.Fatal("failed validation mutated rules")
		}
		config.PortForwards = nil
		changes.apply(config, true)
		if strings.Contains(lab.ownedRules(), "m44-custom") {
			t.Fatal("deleted bridge retained after ChangeSet refresh")
		}
		// Recreate with the same subnet/name, but a new network and container IDs.
		lab.createNetworkAndServices()
		lab.assertMatrix(false)
	})
}
