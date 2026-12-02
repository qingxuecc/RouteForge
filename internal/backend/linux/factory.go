package linux

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/dnsmasq"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/backend/nftables"
	"routeforge/internal/backend/pppoe"
	qosbackend "routeforge/internal/backend/qos"
	routingbackend "routeforge/internal/backend/routing"
	"routeforge/internal/backend/systemd"
	wgbackend "routeforge/internal/backend/wireguard"
	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/transaction"
)

type InterfaceDiscoverer interface {
	Interfaces(context.Context) ([]domain.ObservedInterface, error)
}

type DockerInventoryReader interface {
	List(context.Context) (domain.DockerInventory, error)
}

type Paths struct {
	NetworkManagerConnections string
	SysctlDropIn              string
	DNSMasqInclude            string
	TemporaryDirectory        string
}

func DefaultPaths() Paths {
	return Paths{
		NetworkManagerConnections: "/etc/NetworkManager/system-connections",
		SysctlDropIn:              "/etc/sysctl.d/90-routeforge.conf",
		DNSMasqInclude:            "/etc/dnsmasq.d/routeforge.conf",
	}
}

type ParticipantFactory struct {
	runner       command.Runner
	discoverer   InterfaceDiscoverer
	docker       DockerInventoryReader
	paths        Paths
	secretReader WireGuardSecretReader
	secretStore  *security.SecretStore
}

type WireGuardSecretReader interface {
	WireGuardSecretEnvelope(context.Context, string) (domain.EncryptedSecret, error)
	UplinkSecretEnvelope(context.Context, string) (domain.EncryptedSecret, error)
}

type ParticipantFactoryOption func(*ParticipantFactory)

func WithDockerInventory(docker DockerInventoryReader) ParticipantFactoryOption {
	return func(factory *ParticipantFactory) { factory.docker = docker }
}

func WithNetworkSecrets(reader WireGuardSecretReader, secrets *security.SecretStore) ParticipantFactoryOption {
	return func(factory *ParticipantFactory) {
		factory.secretReader = reader
		factory.secretStore = secrets
	}
}

func NewParticipantFactory(runner command.Runner, discoverer InterfaceDiscoverer, paths Paths, options ...ParticipantFactoryOption) *ParticipantFactory {
	defaults := DefaultPaths()
	if paths.NetworkManagerConnections == "" {
		paths.NetworkManagerConnections = defaults.NetworkManagerConnections
	}
	if paths.SysctlDropIn == "" {
		paths.SysctlDropIn = defaults.SysctlDropIn
	}
	if paths.DNSMasqInclude == "" {
		paths.DNSMasqInclude = defaults.DNSMasqInclude
	}
	factory := &ParticipantFactory{runner: runner, discoverer: discoverer, paths: paths}
	for _, option := range options {
		option(factory)
	}
	return factory
}

func (f *ParticipantFactory) Build(ctx context.Context, config domain.ConfigSnapshot) ([]transaction.Participant, error) {
	if f.runner == nil {
		return nil, fmt.Errorf("Linux participant factory requires a command runner")
	}
	if f.discoverer == nil {
		return nil, fmt.Errorf("Linux participant factory requires an interface discoverer")
	}
	observed, err := f.discoverer.Interfaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover interfaces for ChangeSet: %w", err)
	}
	interfaceNames, err := resolveInterfaceNames(config.Interfaces, observed, config.LAN.BridgeName)
	if err != nil {
		return nil, err
	}
	if err := networkmanager.ValidateProfileOwnership(ctx, f.runner, config, interfaceNames, observed); err != nil {
		return nil, fmt.Errorf("validate NetworkManager bridge ownership: %w", err)
	}
	profiles, err := networkmanager.Render(networkmanager.RenderInput{Config: config, InterfaceNames: interfaceNames})
	if err != nil {
		return nil, err
	}
	wireGuardTunnels, err := f.wireGuardDesired(ctx, config.WireGuardTunnels)
	if err != nil {
		return nil, err
	}
	pppoeUplinks, err := f.pppoeDesired(ctx, config.Uplinks, interfaceNames)
	if err != nil {
		return nil, err
	}
	routingSlots := routingbackend.BuildSlots(config.Uplinks, interfaceNames)
	qosParticipant := qosbackend.NewParticipant(f.runner, config.QoSPolicies, config.Uplinks, interfaceNames)
	uplinkIfNames := make(map[string]string, len(config.Uplinks))
	for _, uplink := range config.Uplinks {
		uplinkIfNames[uplink.ID] = domain.UplinkInterfaceName(uplink, interfaceNames[uplink.InterfaceID])
	}
	wanName, err := resolveWANName(config.Interfaces, interfaceNames)
	if err != nil {
		return nil, err
	}
	wan := configuredWAN(config.Interfaces)
	dockerInventory, err := f.dockerInventory(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover Docker Zone members for ChangeSet: %w", err)
	}
	rules, err := nftables.Render(nftables.RenderInput{
		LAN: config.LAN, Segments: config.Segments, WANInterfaceID: wan.ID, WANIfName: wanName,
		Docker: dockerInventory, PortForwards: config.PortForwards, TrafficRules: config.TrafficRules, WireGuard: config.WireGuardTunnels,
		Uplinks: config.Uplinks, UplinkIfNames: uplinkIfNames, WANGroups: config.WANGroups, RoutingPolicies: config.RoutingPolicies, QoSPolicies: config.QoSPolicies,
	})
	if err != nil {
		return nil, err
	}
	var dnsConfig string
	if len(config.Segments) > 0 {
		dnsConfig, err = dnsmasq.RenderSegmentsWithIPv6(config.Segments, config.IPv6)
	} else {
		dnsConfig, err = dnsmasq.Render(config.LAN, config.DHCP)
	}
	if err != nil {
		return nil, err
	}
	dnsHealth := dnsmasq.HealthConfig{}
	if config.DHCP.Enabled {
		lan, err := netip.ParsePrefix(config.LAN.CIDR)
		if err != nil {
			return nil, fmt.Errorf("parse LAN address for DNS health check: %w", err)
		}
		dnsHealth.DNSAddress = net.JoinHostPort(lan.Addr().String(), "53")
	}
	interfaceMACs := make(map[string]string, len(interfaceNames))
	for _, item := range config.Interfaces {
		name := interfaceNames[item.ID]
		if name == "" {
			continue
		}
		mac, err := canonicalMAC(item.PermanentMAC)
		if err != nil {
			return nil, fmt.Errorf("canonicalize managed interface %s for health check: %w", item.ID, err)
		}
		interfaceMACs[name] = mac
	}
	participants := []transaction.Participant{
		networkmanager.NewParticipantWithHealthAndTakeoverMappings(f.runner, f.paths.NetworkManagerConnections, profiles, takeoverConnections(config.Segments), networkmanager.HealthConfig{
			InterfaceMACs:       interfaceMACs,
			LANBridge:           config.LAN.BridgeName,
			LANCIDR:             config.LAN.CIDR,
			WANIfName:           wanName,
			WANGateway:          wan.IPv4.Gateway,
			RequireDefaultRoute: wan.DefaultRoute,
		}),
	}
	if len(wireGuardTunnels) > 0 {
		participants = append(participants, wgbackend.NewParticipant(f.runner, f.secretStore, f.paths.TemporaryDirectory, wireGuardTunnels))
	}
	if len(pppoeUplinks) > 0 {
		participants = append(participants, pppoe.NewParticipant(f.runner, f.secretStore, f.paths.NetworkManagerConnections, pppoeUplinks))
	}
	participants = append(participants, routingbackend.NewParticipant(f.runner, routingSlots))
	if len(config.Uplinks) > 0 || len(config.QoSPolicies) > 0 {
		participants = append(participants, qosParticipant)
	}
	participants = append(participants,
		systemd.NewSysctlParticipant(f.runner, f.paths.SysctlDropIn, config.Forwarding.Enabled),
		nftables.NewParticipant(f.runner, f.paths.TemporaryDirectory, rules),
		dnsmasq.NewParticipantWithHealth(f.runner, f.paths.DNSMasqInclude, dnsConfig, dnsHealth),
	)
	return participants, nil
}

func takeoverConnections(segments []domain.NetworkSegment) []networkmanager.ConnectionTakeover {
	seen := make(map[string]bool)
	result := make([]networkmanager.ConnectionTakeover, 0)
	for _, segment := range segments {
		for _, id := range segment.TakeoverConnectionIDs {
			if id = strings.TrimSpace(id); id != "" && !seen[id] {
				seen[id] = true
				result = append(result, networkmanager.ConnectionTakeover{ID: id, ReplacementID: "routeforge:bridge:" + segment.BridgeName})
			}
		}
	}
	sort.Slice(result, func(left, right int) bool { return result[left].ID < result[right].ID })
	return result
}

func (f *ParticipantFactory) pppoeDesired(ctx context.Context, uplinks []domain.Uplink, interfaceNames map[string]string) ([]pppoe.DesiredUplink, error) {
	result := make([]pppoe.DesiredUplink, 0)
	for _, uplink := range uplinks {
		if !uplink.Enabled || uplink.Type != domain.UplinkPPPoE {
			continue
		}
		if f.secretReader == nil || f.secretStore == nil {
			return nil, fmt.Errorf("PPPoE secrets are not configured")
		}
		envelope, err := f.secretReader.UplinkSecretEnvelope(ctx, uplink.ID)
		if err != nil {
			return nil, fmt.Errorf("read PPPoE secret %s: %w", uplink.ID, err)
		}
		raw, err := f.secretStore.Open("pppoe:"+uplink.ID, envelope)
		if err != nil {
			return nil, fmt.Errorf("decrypt PPPoE secret %s: %w", uplink.ID, err)
		}
		var secret domain.PPPoESecret
		if err := json.Unmarshal(raw, &secret); err != nil || secret.Password == "" {
			return nil, fmt.Errorf("decode PPPoE secret %s", uplink.ID)
		}
		parent := interfaceNames[uplink.InterfaceID]
		if parent == "" {
			return nil, fmt.Errorf("PPPoE uplink %s parent interface is unavailable", uplink.ID)
		}
		result = append(result, pppoe.DesiredUplink{Uplink: uplink, Password: secret.Password, ParentIfName: parent})
	}
	return result, nil
}

func (f *ParticipantFactory) wireGuardDesired(ctx context.Context, tunnels []domain.WireGuardTunnel) ([]wgbackend.DesiredTunnel, error) {
	if len(tunnels) == 0 {
		return nil, nil
	}
	if f.secretReader == nil || f.secretStore == nil {
		return nil, fmt.Errorf("WireGuard secrets are not configured")
	}
	result := make([]wgbackend.DesiredTunnel, 0, len(tunnels))
	for _, tunnel := range tunnels {
		envelope, err := f.secretReader.WireGuardSecretEnvelope(ctx, tunnel.ID)
		if err != nil {
			return nil, fmt.Errorf("read WireGuard secret %s: %w", tunnel.ID, err)
		}
		raw, err := f.secretStore.Open("wireguard:"+tunnel.ID, envelope)
		if err != nil {
			return nil, fmt.Errorf("decrypt WireGuard secret %s: %w", tunnel.ID, err)
		}
		var values domain.WireGuardSecrets
		if err := json.Unmarshal(raw, &values); err != nil {
			return nil, fmt.Errorf("decode WireGuard secret %s: %w", tunnel.ID, err)
		}
		result = append(result, wgbackend.DesiredTunnel{Tunnel: tunnel, Secrets: values})
	}
	return result, nil
}

func (f *ParticipantFactory) dockerInventory(ctx context.Context) (domain.DockerInventory, error) {
	if f.docker == nil {
		return domain.DockerInventory{}, nil
	}
	inventory, err := f.docker.List(ctx)
	if err != nil {
		return domain.DockerInventory{}, err
	}
	return inventory, nil
}

func configuredWAN(interfaces []domain.ManagedInterface) domain.ManagedInterface {
	for _, item := range interfaces {
		if item.Purpose == domain.PurposeWAN {
			return item
		}
	}
	return domain.ManagedInterface{}
}

func resolveInterfaceNames(managed []domain.ManagedInterface, observed []domain.ObservedInterface, managedBridgeName string) (map[string]string, error) {
	observedByMAC := make(map[string]string, len(observed))
	for _, item := range observed {
		// A Linux bridge commonly inherits a port's MAC. It is a RouteForge
		// synthetic interface, never a candidate for a managed physical port.
		if item.IfName == managedBridgeName {
			continue
		}
		mac, err := canonicalMAC(item.MAC)
		if err != nil {
			continue
		}
		if existing := observedByMAC[mac]; existing != "" && existing != item.IfName {
			return nil, fmt.Errorf("multiple observed interfaces use MAC %s", mac)
		}
		observedByMAC[mac] = item.IfName
	}
	result := make(map[string]string, len(managed))
	managedByMAC := make(map[string]string, len(managed))
	for _, item := range managed {
		if item.Purpose != domain.PurposeWAN && item.Purpose != domain.PurposeLANPort && item.Purpose != domain.PurposeSegmentPort {
			continue
		}
		mac, err := canonicalMAC(item.PermanentMAC)
		if err != nil {
			return nil, fmt.Errorf("managed interface %s has invalid permanent MAC: %w", item.ID, err)
		}
		if existing := managedByMAC[mac]; existing != "" && existing != item.ID {
			return nil, fmt.Errorf("managed interfaces %s and %s use the same permanent MAC %s", existing, item.ID, mac)
		}
		name := observedByMAC[mac]
		if name == "" {
			return nil, fmt.Errorf("managed interface %s with MAC %s is not present", item.ID, mac)
		}
		result[item.ID] = name
		managedByMAC[mac] = item.ID
	}
	return result, nil
}

func resolveWANName(interfaces []domain.ManagedInterface, names map[string]string) (string, error) {
	wanName := ""
	for _, item := range interfaces {
		if item.Purpose != domain.PurposeWAN {
			continue
		}
		candidate := names[item.ID]
		if candidate == "" {
			continue
		}
		if wanName == "" || candidate < wanName {
			wanName = candidate
		}
	}
	if wanName == "" {
		return "", fmt.Errorf("a present WAN interface is required")
	}
	return wanName, nil
}

func canonicalMAC(value string) (string, error) {
	parsed, err := net.ParseMAC(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	return strings.ToLower(parsed.String()), nil
}
