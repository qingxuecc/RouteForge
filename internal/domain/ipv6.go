package domain

type IPv6WANMode string

const (
	IPv6WANDisabled IPv6WANMode = "disabled"
	IPv6WANDHCPv6PD IPv6WANMode = "dhcpv6_pd"
	IPv6WANStatic   IPv6WANMode = "static"
)

type IPv6SegmentMode string

const (
	IPv6SegmentDisabled  IPv6SegmentMode = "disabled"
	IPv6SegmentDelegated IPv6SegmentMode = "delegated"
	IPv6SegmentStatic    IPv6SegmentMode = "static"
)

type IPv6AddressMode string

const (
	IPv6SLAAC     IPv6AddressMode = "slaac"
	IPv6Stateless IPv6AddressMode = "stateless_dhcpv6"
	IPv6Stateful  IPv6AddressMode = "stateful_dhcpv6"
)

type IPv6WANConfig struct {
	Mode         IPv6WANMode `json:"mode"`
	PrefixHint   string      `json:"prefixHint,omitempty"`
	StaticPrefix string      `json:"staticPrefix,omitempty"`
}
type IPv6SegmentConfig struct {
	SegmentID    string          `json:"segmentId"`
	Mode         IPv6SegmentMode `json:"mode"`
	SubnetID     uint16          `json:"subnetId"`
	StaticPrefix string          `json:"staticPrefix,omitempty"`
	AddressMode  IPv6AddressMode `json:"addressMode"`
	RDNSS        []string        `json:"rdnss,omitempty"`
}
type IPv6Config struct {
	WAN      IPv6WANConfig       `json:"wan"`
	Segments []IPv6SegmentConfig `json:"segments"`
}

func DefaultIPv6Config() IPv6Config {
	return IPv6Config{WAN: IPv6WANConfig{Mode: IPv6WANDisabled}, Segments: []IPv6SegmentConfig{}}
}
