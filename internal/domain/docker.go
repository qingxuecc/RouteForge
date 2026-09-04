package domain

import "time"

type DockerPortExposure string

const (
	DockerExposureAllInterfaces DockerPortExposure = "all_interfaces"
	DockerExposureLoopback      DockerPortExposure = "loopback"
	DockerExposureSpecific      DockerPortExposure = "specific_address"
)

type DockerInventory struct {
	Available      bool                  `json:"available"`
	Diagnostic     string                `json:"diagnostic,omitempty"`
	ObservedAt     time.Time             `json:"observedAt"`
	Engine         DockerEngine          `json:"engine"`
	Networks       []DockerNetwork       `json:"networks"`
	Containers     []DockerContainer     `json:"containers"`
	PublishedPorts []DockerPublishedPort `json:"publishedPorts"`
}

type DockerEngine struct {
	Version    string `json:"version"`
	APIVersion string `json:"apiVersion"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
}

type DockerNetwork struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Driver        string   `json:"driver"`
	InterfaceName string   `json:"interfaceName,omitempty"`
	Scope         string   `json:"scope"`
	Internal      bool     `json:"internal"`
	Attachable    bool     `json:"attachable"`
	IPv4Subnets   []string `json:"ipv4Subnets"`
	IPv4Gateways  []string `json:"ipv4Gateways"`
}

type DockerContainerNetwork struct {
	NetworkID   string `json:"networkId"`
	Name        string `json:"name"`
	IPv4Address string `json:"ipv4Address,omitempty"`
	IPv6Address string `json:"ipv6Address,omitempty"`
}

type DockerContainer struct {
	ID       string                   `json:"id"`
	Names    []string                 `json:"names"`
	Image    string                   `json:"image"`
	State    string                   `json:"state"`
	Status   string                   `json:"status"`
	Networks []DockerContainerNetwork `json:"networks"`
}

type DockerPublishedPort struct {
	ContainerID   string             `json:"containerId"`
	ContainerName string             `json:"containerName"`
	HostIP        string             `json:"hostIp"`
	HostPort      uint16             `json:"hostPort"`
	ContainerPort uint16             `json:"containerPort"`
	Protocol      string             `json:"protocol"`
	Exposure      DockerPortExposure `json:"exposure"`
}
