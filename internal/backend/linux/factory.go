package linux

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/dnsmasq"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/backend/nftables"
	"routeforge/internal/backend/systemd"
	"routeforge/internal/domain"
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
	runner     command.Runner
	discoverer InterfaceDiscoverer
	docker     DockerInventoryReader
	paths      Paths
}

type ParticipantFactoryOption func(*ParticipantFactory)

func WithDockerInventory(docker DockerInventoryReader) ParticipantFactoryOption {
	return func(factory *ParticipantFactory) { factory.docker = docker }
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
	profiles, err := networkmanager.Render(networkmanager.RenderInput{Config: config, InterfaceNames: interfaceNames})
	if err != nil {
		return nil, err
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
		LAN: config.LAN, WANInterfaceID: wan.ID, WANIfName: wanName,
		Docker: dockerInventory, PortForwards: config.PortForwards,
	})
	if err != nil {
		return nil, err
	}
	dnsConfig, err := dnsmasq.Render(config.LAN, config.DHCP)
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
	return []transaction.Participant{
		networkmanager.NewParticipantWithHealth(f.runner, f.paths.NetworkManagerConnections, profiles, networkmanager.HealthConfig{
			InterfaceMACs:       interfaceMACs,
			LANBridge:           config.LAN.BridgeName,
			LANCIDR:             config.LAN.CIDR,
			WANIfName:           wanName,
			WANGateway:          wan.IPv4.Gateway,
			RequireDefaultRoute: wan.DefaultRoute,
		}),
		systemd.NewSysctlParticipant(f.runner, f.paths.SysctlDropIn, config.Forwarding.Enabled),
		nftables.NewParticipant(f.runner, f.paths.TemporaryDirectory, rules),
		dnsmasq.NewParticipantWithHealth(f.runner, f.paths.DNSMasqInclude, dnsConfig, dnsHealth),
	}, nil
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
		if item.Purpose != domain.PurposeWAN && item.Purpose != domain.PurposeLANPort {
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
		if wanName != "" {
			return "", fmt.Errorf("multiple WAN interfaces are configured")
		}
		wanName = names[item.ID]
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
