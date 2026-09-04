package docker

import (
	"net"
	"regexp"
	"sort"
	"strings"
	"time"

	"routeforge/internal/domain"
)

const dockerBridgeNameOption = "com.docker.network.bridge.name"

var dockerNetworkID = regexp.MustCompile(`^[a-f0-9]{12,}$`)

func inventory(version versionResponse, networks []networkResponse, containers []containerResponse, observedAt time.Time) domain.DockerInventory {
	result := domain.DockerInventory{
		Available: true, ObservedAt: observedAt,
		Engine:   domain.DockerEngine{Version: version.Version, APIVersion: version.APIVersion, OS: version.OS, Arch: version.Arch},
		Networks: make([]domain.DockerNetwork, 0, len(networks)), Containers: make([]domain.DockerContainer, 0, len(containers)),
		PublishedPorts: []domain.DockerPublishedPort{},
	}
	for _, network := range networks {
		result.Networks = append(result.Networks, mapNetwork(network))
	}
	for _, container := range containers {
		item := mapContainer(container)
		result.Containers = append(result.Containers, item)
		result.PublishedPorts = append(result.PublishedPorts, mapPublishedPorts(container, firstName(item))...)
	}
	sortInventory(&result)
	return result
}

func mapNetwork(network networkResponse) domain.DockerNetwork {
	item := domain.DockerNetwork{ID: network.ID, Name: network.Name, Driver: network.Driver, InterfaceName: dockerBridgeInterface(network), Scope: network.Scope, Internal: network.Internal, Attachable: network.Attachable, IPv4Subnets: []string{}, IPv4Gateways: []string{}}
	for _, config := range network.IPAM.Config {
		if isIPv4Prefix(config.Subnet) {
			item.IPv4Subnets = append(item.IPv4Subnets, config.Subnet)
			item.IPv4Gateways = append(item.IPv4Gateways, config.Gateway)
		}
	}
	return item
}

func dockerBridgeInterface(network networkResponse) string {
	if network.Driver != "bridge" {
		return ""
	}
	if name := network.Options[dockerBridgeNameOption]; validInterfaceName(name) {
		return name
	}
	if network.Name == "bridge" {
		return "docker0"
	}
	if dockerNetworkID.MatchString(network.ID) {
		return "br-" + network.ID[:12]
	}
	return ""
}

func validInterfaceName(value string) bool {
	if len(value) == 0 || len(value) > 15 {
		return false
	}
	for _, character := range value {
		if !((character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') || character == '_' || character == '.' || character == '-') {
			return false
		}
	}
	return true
}

func mapContainer(container containerResponse) domain.DockerContainer {
	item := domain.DockerContainer{ID: container.ID, Names: normalizeNames(container.Names), Image: container.Image, State: container.State, Status: container.Status, Networks: []domain.DockerContainerNetwork{}}
	for name, network := range container.NetworkSettings.Networks {
		item.Networks = append(item.Networks, domain.DockerContainerNetwork{NetworkID: network.NetworkID, Name: name, IPv4Address: network.IPAddress, IPv6Address: network.GlobalIPv6Address})
	}
	sort.Slice(item.Networks, func(i, j int) bool { return item.Networks[i].Name < item.Networks[j].Name })
	return item
}

func mapPublishedPorts(container containerResponse, containerName string) []domain.DockerPublishedPort {
	result := []domain.DockerPublishedPort{}
	for _, port := range container.Ports {
		if port.PublicPort == 0 {
			continue
		}
		result = append(result, domain.DockerPublishedPort{
			ContainerID: container.ID, ContainerName: containerName, HostIP: port.IP, HostPort: port.PublicPort,
			ContainerPort: port.PrivatePort, Protocol: strings.ToLower(port.Type), Exposure: exposure(port.IP),
		})
	}
	return result
}

func sortInventory(inventory *domain.DockerInventory) {
	sort.Slice(inventory.Networks, func(i, j int) bool { return inventory.Networks[i].Name < inventory.Networks[j].Name })
	sort.Slice(inventory.Containers, func(i, j int) bool { return firstName(inventory.Containers[i]) < firstName(inventory.Containers[j]) })
	sort.Slice(inventory.PublishedPorts, func(i, j int) bool {
		left, right := inventory.PublishedPorts[i], inventory.PublishedPorts[j]
		if left.HostPort != right.HostPort {
			return left.HostPort < right.HostPort
		}
		if left.Protocol != right.Protocol {
			return left.Protocol < right.Protocol
		}
		return left.ContainerName < right.ContainerName
	})
}

func normalizeNames(names []string) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		if name = strings.TrimPrefix(name, "/"); name != "" {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

func firstName(container domain.DockerContainer) string {
	if len(container.Names) > 0 {
		return container.Names[0]
	}
	return container.ID
}

func isIPv4Prefix(value string) bool {
	ip, _, err := net.ParseCIDR(value)
	return err == nil && ip.To4() != nil
}

func exposure(hostIP string) domain.DockerPortExposure {
	if hostIP == "" || hostIP == "0.0.0.0" || hostIP == "::" {
		return domain.DockerExposureAllInterfaces
	}
	ip := net.ParseIP(hostIP)
	if ip != nil && ip.IsLoopback() {
		return domain.DockerExposureLoopback
	}
	return domain.DockerExposureSpecific
}
