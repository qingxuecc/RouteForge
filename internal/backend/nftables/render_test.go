package nftables

import (
	"strings"
	"testing"

	"routeforge/internal/domain"
)

func TestRenderBuildsDockerAwareDefaultDenyRules(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "enp1s0",
		Docker: domain.DockerInventory{Available: true, Networks: []domain.DockerNetwork{
			{ID: "default", Driver: "bridge", InterfaceName: "docker0"},
			{ID: "custom", Driver: "bridge", InterfaceName: "br-abcdef012345"},
			{ID: "duplicate", Driver: "bridge", InterfaceName: "docker0"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`iifname "br-lan" accept comment "routeforge:zone-lan-input-accept"`,
		`iifname "br-lan" oifname { "br-abcdef012345", "docker0" } accept comment "routeforge:zone-lan-docker"`,
		`iifname { "br-abcdef012345", "docker0" } oifname "enp1s0" accept comment "routeforge:zone-docker-wan"`,
		`iifname { "br-abcdef012345", "docker0" } oifname "br-lan" drop comment "routeforge:zone-docker-lan-deny"`,
		`iifname "enp1s0" oifname { "br-abcdef012345", "docker0" } drop comment "routeforge:zone-wan-docker-deny"`,
		`priority filter + 10; policy accept;`,
	} {
		if !strings.Contains(rules, expected) {
			t.Fatalf("rules do not contain %q:\n%s", expected, rules)
		}
	}
	if strings.Contains(rules, "flush ruleset") || strings.Contains(rules, "table ip docker") || strings.Contains(rules, "masquerade comment \"routeforge:docker") {
		t.Fatalf("rules cross the Docker ownership boundary:\n%s", rules)
	}
}

func TestRenderAllowsLANAccessToRouterByDefault(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "wan0",
		TrafficRules: []domain.TrafficRule{{
			ID: "block-lan-ssh", Name: "Block LAN SSH", Enabled: true, Priority: 10, Family: domain.TrafficFamilyAny,
			Protocol: domain.TrafficProtocolTCP, SourceZone: domain.ZoneLAN, DestinationZone: domain.ZoneDevice,
			DestinationPort: 22, Action: domain.TrafficActionDrop,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rules, `iifname "br-lan" accept comment "routeforge:zone-lan-input-accept"`) {
		t.Fatalf("LAN-to-router default allow is missing:\n%s", rules)
	}
	if strings.Contains(rules, `routeforge:zone-lan-input-deny`) {
		t.Fatalf("LAN-to-router traffic is still denied:\n%s", rules)
	}
	customDeny := `iifname "br-lan" tcp dport 22 drop comment "routeforge:traffic-rule:block-lan-ssh"`
	defaultAllow := `iifname "br-lan" accept comment "routeforge:zone-lan-input-accept"`
	if !strings.Contains(rules, customDeny) || strings.Index(rules, customDeny) > strings.Index(rules, defaultAllow) {
		t.Fatalf("explicit LAN-to-router rule does not precede the default allow:\n%s", rules)
	}
}

func TestRenderRejectsUnsafeDockerBridgeName(t *testing.T) {
	_, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "enp1s0",
		Docker: domain.DockerInventory{Available: true, Networks: []domain.DockerNetwork{{Driver: "bridge", InterfaceName: `docker0\" drop`}}},
	})
	if err == nil {
		t.Fatal("expected unsafe Docker bridge name to be rejected")
	}
}

func TestRenderAddsExplicitLANPortForwardBeforeDefaultDeny(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANInterfaceID: "wan-1", WANIfName: "enp1s0",
		PortForwards: []domain.PortForward{{
			ID: "forward-lan", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443,
			TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 443,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	filterRule := `iifname "enp1s0" oifname "br-lan" ip daddr 10.10.1.50 tcp dport 443 ct state new ct status dnat ct original proto-dst 8443 accept comment "routeforge:port-forward:forward-lan"`
	natRule := `iifname "enp1s0" fib daddr type local tcp dport 8443 dnat to 10.10.1.50:443 comment "routeforge:port-forward:forward-lan"`
	if !strings.Contains(rules, filterRule) || !strings.Contains(rules, natRule) || !strings.Contains(rules, "priority dstnat - 10") {
		t.Fatalf("port-forward rules are incomplete:\n%s", rules)
	}
	if strings.Index(rules, filterRule) > strings.Index(rules, `routeforge:zone-wan-lan-deny`) {
		t.Fatalf("port-forward exception must precede WAN default deny:\n%s", rules)
	}
	if strings.Index(rules, filterRule) > strings.Index(rules, `routeforge:wan-boundary-deny`) {
		t.Fatal("explicit forward must precede the lifecycle boundary deny")
	}
}

func TestRenderAddsPublishedDockerTargetPortForward(t *testing.T) {
	inventory := domain.DockerInventory{
		Available:      true,
		Networks:       []domain.DockerNetwork{{ID: "network-1", Driver: "bridge", InterfaceName: "docker0"}},
		Containers:     []domain.DockerContainer{{ID: "container-1", Networks: []domain.DockerContainerNetwork{{NetworkID: "network-1", IPv4Address: "172.17.0.2"}}}},
		PublishedPorts: []domain.DockerPublishedPort{{ContainerID: "container-1", HostPort: 8080, ContainerPort: 80, Protocol: "tcp", Exposure: domain.DockerExposureAllInterfaces}},
	}
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANInterfaceID: "wan-1", WANIfName: "enp1s0", Docker: inventory,
		PortForwards: []domain.PortForward{{ID: "forward-docker", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8080, TargetZone: domain.ZoneDocker, TargetIP: "172.17.0.2", TargetPort: 80}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rules, `oifname "docker0" ip daddr 172.17.0.2 tcp dport 80`) || !strings.Contains(rules, `tcp dport 8080 dnat to 172.17.0.2:80`) {
		t.Fatalf("Docker port-forward rules are incomplete:\n%s", rules)
	}
}

func TestRenderRejectsUnpublishedDockerTarget(t *testing.T) {
	inventory := domain.DockerInventory{
		Available:  true,
		Networks:   []domain.DockerNetwork{{ID: "network-1", Driver: "bridge", InterfaceName: "docker0"}},
		Containers: []domain.DockerContainer{{ID: "container-1", Networks: []domain.DockerContainerNetwork{{NetworkID: "network-1", IPv4Address: "172.17.0.2"}}}},
	}
	_, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANInterfaceID: "wan-1", WANIfName: "enp1s0", Docker: inventory,
		PortForwards: []domain.PortForward{{ID: "forward-docker", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8080, TargetZone: domain.ZoneDocker, TargetIP: "172.17.0.2", TargetPort: 80}},
	})
	if err == nil {
		t.Fatal("expected an unpublished Docker target to be rejected")
	}
}

func TestRenderRejectsPortForwardThatShadowsDockerHostPort(t *testing.T) {
	_, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANInterfaceID: "wan-1", WANIfName: "enp1s0",
		Docker: domain.DockerInventory{Available: true, PublishedPorts: []domain.DockerPublishedPort{{
			ContainerID: "other", HostPort: 8443, ContainerPort: 443, Protocol: "tcp", Exposure: domain.DockerExposureAllInterfaces,
		}}},
		PortForwards: []domain.PortForward{{ID: "forward-lan", WANInterfaceID: "wan-1", Protocol: domain.ProtocolTCP, ExternalPort: 8443, TargetZone: domain.ZoneLAN, TargetIP: "10.10.1.50", TargetPort: 443}},
	})
	if err == nil {
		t.Fatal("expected Docker host-port collision to be rejected")
	}
}

func TestRenderProtectsManagedBoundariesWithoutDockerDiscovery(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "wan0",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		`iifname "wan0" drop comment "routeforge:wan-boundary-deny"`,
		`iifname != "br-lan" oifname "br-lan" drop comment "routeforge:lan-boundary-deny"`,
		`ct state established,related accept comment "routeforge:input-established"`,
	} {
		if !strings.Contains(rules, rule) {
			t.Fatalf("missing lifecycle-safe boundary %q:\n%s", rule, rules)
		}
	}
	if strings.Count(rules, "policy accept;") != 3 {
		t.Fatal("unmanaged-to-unmanaged traffic must retain host policy")
	}
}

func TestRenderAllowsWANIPv6ControlTrafficBeforeDefaultDeny(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "wan0",
		TrafficRules: []domain.TrafficRule{{
			ID: "allow-ss", Name: "allow-ss", Enabled: true, Priority: 100, Family: domain.TrafficFamilyAny,
			Protocol: domain.TrafficProtocolTCP, SourceZone: domain.ZoneWAN, DestinationZone: domain.ZoneDevice,
			DestinationPort: 8388, Action: domain.TrafficActionAccept,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		`iifname "wan0" meta l4proto ipv6-icmp icmpv6 type { destination-unreachable, packet-too-big, time-exceeded, parameter-problem, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert } accept comment "routeforge:wan-essential-icmpv6"`,
		`iifname "wan0" meta nfproto ipv6 udp sport 547 udp dport 546 accept comment "routeforge:wan-dhcpv6-client"`,
	} {
		if !strings.Contains(rules, rule) {
			t.Fatalf("missing WAN IPv6 control rule %q:\n%s", rule, rules)
		}
		if strings.Index(rules, rule) > strings.Index(rules, `routeforge:zone-wan-input-deny`) {
			t.Fatalf("WAN IPv6 control rule follows the default deny:\n%s", rules)
		}
	}
}

func TestRenderPlacesTrafficRulesBeforeDefaultZonePolicy(t *testing.T) {
	rules, err := Render(RenderInput{
		LAN: domain.LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"}, WANIfName: "wan0",
		TrafficRules: []domain.TrafficRule{
			{ID: "block-web", Name: "Block web", Enabled: true, Priority: 10, Family: domain.TrafficFamilyIPv4, Protocol: domain.TrafficProtocolTCP, SourceZone: domain.ZoneLAN, DestinationZone: domain.ZoneWAN, DestinationPort: 443, Action: domain.TrafficActionDrop},
			{ID: "allow-admin", Name: "Allow admin", Enabled: true, Priority: 20, Family: domain.TrafficFamilyIPv4, Protocol: domain.TrafficProtocolTCP, SourceZone: domain.ZoneWAN, SourceCIDR: "192.0.2.0/24", DestinationZone: domain.ZoneDevice, DestinationPort: 8443, Action: domain.TrafficActionAccept},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	block := `iifname "br-lan" oifname "wan0" meta nfproto ipv4 tcp dport 443 drop comment "routeforge:traffic-rule:block-web"`
	allow := `iifname "wan0" meta nfproto ipv4 ip saddr 192.0.2.0/24 tcp dport 8443 accept comment "routeforge:traffic-rule:allow-admin"`
	if !strings.Contains(rules, block) || !strings.Contains(rules, allow) {
		t.Fatalf("custom traffic rules are missing:\n%s", rules)
	}
	if strings.Index(rules, block) > strings.Index(rules, `routeforge:zone-lan-wan`) || strings.Index(rules, allow) > strings.Index(rules, `routeforge:zone-wan-input-deny`) {
		t.Fatalf("custom traffic rules must precede default policy:\n%s", rules)
	}
}
