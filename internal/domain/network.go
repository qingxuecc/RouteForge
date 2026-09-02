package domain

type LANConfig struct {
	BridgeName       string   `json:"bridgeName"`
	CIDR             string   `json:"cidr"`
	PortInterfaceIDs []string `json:"portInterfaceIds"`
}

type DHCPConfig struct {
	Enabled     bool     `json:"enabled"`
	RangeStart  string   `json:"rangeStart"`
	RangeEnd    string   `json:"rangeEnd"`
	Lease       string   `json:"lease"`
	Domain      string   `json:"domain"`
	UpstreamDNS []string `json:"upstreamDns"`
}

type IPv4Forwarding struct {
	Enabled bool `json:"enabled"`
}

type NetworkSettings struct {
	LAN        LANConfig      `json:"lan"`
	DHCP       DHCPConfig     `json:"dhcp"`
	Forwarding IPv4Forwarding `json:"forwarding"`
}

func DefaultNetworkSettings() NetworkSettings {
	return NetworkSettings{
		LAN:        LANConfig{BridgeName: "br-lan", CIDR: "10.10.1.1/24"},
		DHCP:       DHCPConfig{Enabled: true, RangeStart: "10.10.1.100", RangeEnd: "10.10.1.200", Lease: "12h", Domain: "lan"},
		Forwarding: IPv4Forwarding{Enabled: true},
	}
}
