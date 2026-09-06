package domain

import "time"

type InterfacePurpose string

const (
	PurposeUnassigned  InterfacePurpose = "unassigned"
	PurposeWAN         InterfacePurpose = "wan"
	PurposeLANPort     InterfacePurpose = "lan_bridge_port"
	PurposeSegmentPort InterfacePurpose = "segment_port"
)

func (p InterfacePurpose) Valid() bool {
	return p == PurposeUnassigned || p == PurposeWAN || p == PurposeLANPort || p == PurposeSegmentPort
}

type IPv4Method string

const (
	IPv4DHCP   IPv4Method = "dhcp"
	IPv4Static IPv4Method = "static"
	IPv4None   IPv4Method = "none"
)

func (m IPv4Method) Valid() bool {
	return m == IPv4DHCP || m == IPv4Static || m == IPv4None
}

type IPv4Config struct {
	Method  IPv4Method `json:"method"`
	CIDR    string     `json:"cidr,omitempty"`
	Gateway string     `json:"gateway,omitempty"`
	DNS     []string   `json:"dns,omitempty"`
}

type ObservedInterface struct {
	ObservedID string   `json:"observedId"`
	IfName     string   `json:"ifname"`
	MAC        string   `json:"mac"`
	MTU        int      `json:"mtu"`
	Flags      []string `json:"flags"`
	Addresses  []string `json:"addresses"`
	IsLoopback bool     `json:"isLoopback"`
}

type ManagedInterface struct {
	ID           string           `json:"id"`
	DisplayName  string           `json:"displayName"`
	PermanentMAC string           `json:"permanentMac"`
	Purpose      InterfacePurpose `json:"purpose"`
	IPv4         IPv4Config       `json:"ipv4"`
	DefaultRoute bool             `json:"defaultRoute"`
	MTU          int              `json:"mtu"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

type InterfaceView struct {
	ObservedInterface
	Managed        *ManagedInterface `json:"managed,omitempty"`
	BindingState   string            `json:"bindingState"`
	AllowedActions []string          `json:"allowedActions"`
}

type InterfaceConfigRequest struct {
	DisplayName  string           `json:"displayName"`
	Purpose      InterfacePurpose `json:"purpose"`
	IPv4         IPv4Config       `json:"ipv4"`
	DefaultRoute bool             `json:"defaultRoute"`
	MTU          int              `json:"mtu"`
}

type ConfigSnapshot struct {
	Generation       int64              `json:"generation"`
	Interfaces       []ManagedInterface `json:"interfaces"`
	LAN              LANConfig          `json:"lan"`
	DHCP             DHCPConfig         `json:"dhcp"`
	Forwarding       IPv4Forwarding     `json:"forwarding"`
	PortForwards     []PortForward      `json:"portForwards"`
	TrafficRules     []TrafficRule      `json:"trafficRules,omitempty"`
	Segments         []NetworkSegment   `json:"segments,omitempty"`
	WireGuardTunnels []WireGuardTunnel  `json:"wireguardTunnels,omitempty"`
	IPv6             IPv6Config         `json:"ipv6"`
	Uplinks          []Uplink           `json:"uplinks,omitempty"`
	WANGroups        []WANGroup         `json:"wanGroups,omitempty"`
	RoutingPolicies  []RoutingPolicy    `json:"routingPolicies,omitempty"`
	QoSPolicies      []QoSPolicy        `json:"qosPolicies,omitempty"`
}
