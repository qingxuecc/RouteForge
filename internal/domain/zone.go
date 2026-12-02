package domain

type ZoneID string

const (
	ZoneLAN    ZoneID = "lan"
	ZoneDocker ZoneID = "docker"
	ZoneWAN    ZoneID = "wan"
	ZoneGuest  ZoneID = "guest"
	ZoneVPN    ZoneID = "vpn"
)

type ZoneInputPolicy string

const (
	ZoneInputAccept      ZoneInputPolicy = "accept"
	ZoneInputRestricted  ZoneInputPolicy = "restricted"
	ZoneInputHostDefault ZoneInputPolicy = "host_default"
	ZoneInputDrop        ZoneInputPolicy = "drop"
)

type ZoneAction string

const (
	ZoneActionAccept ZoneAction = "accept"
	ZoneActionDrop   ZoneAction = "drop"
)

type ZoneMemberKind string

const (
	ZoneMemberInterface     ZoneMemberKind = "interface"
	ZoneMemberDockerNetwork ZoneMemberKind = "docker_network"
)

type Zone struct {
	ID          ZoneID          `json:"id"`
	Name        string          `json:"name"`
	InputPolicy ZoneInputPolicy `json:"inputPolicy"`
	Members     []ZoneMember    `json:"members"`
}

type ZoneMember struct {
	Kind          ZoneMemberKind `json:"kind"`
	ResourceID    string         `json:"resourceId"`
	Name          string         `json:"name"`
	InterfaceName string         `json:"interfaceName,omitempty"`
	CIDRs         []string       `json:"cidrs"`
}

type ZoneForwardPolicy struct {
	Source      ZoneID     `json:"source"`
	Destination ZoneID     `json:"destination"`
	Action      ZoneAction `json:"action"`
	Reason      string     `json:"reason"`
}

type FirewallOwnership struct {
	OwnedTables          []string `json:"ownedTables"`
	DockerMode           string   `json:"dockerMode"`
	ProhibitedOperations []string `json:"prohibitedOperations"`
}

type ZoneOverview struct {
	Generation       int64               `json:"generation"`
	DockerAvailable  bool                `json:"dockerAvailable"`
	DockerDiagnostic string              `json:"dockerDiagnostic,omitempty"`
	Zones            []Zone              `json:"zones"`
	ForwardPolicies  []ZoneForwardPolicy `json:"forwardPolicies"`
	Ownership        FirewallOwnership   `json:"ownership"`
}

func DefaultZoneForwardPolicies() []ZoneForwardPolicy {
	return []ZoneForwardPolicy{
		{Source: ZoneLAN, Destination: ZoneWAN, Action: ZoneActionAccept, Reason: "LAN clients may reach the WAN"},
		{Source: ZoneLAN, Destination: ZoneDocker, Action: ZoneActionAccept, Reason: "LAN clients may reach Docker services"},
		{Source: ZoneGuest, Destination: ZoneWAN, Action: ZoneActionAccept, Reason: "Guest clients may reach only the WAN"},
		{Source: ZoneDocker, Destination: ZoneWAN, Action: ZoneActionAccept, Reason: "containers may reach the WAN"},
		{Source: ZoneDocker, Destination: ZoneLAN, Action: ZoneActionDrop, Reason: "containers cannot initiate connections to LAN clients"},
		{Source: ZoneGuest, Destination: ZoneLAN, Action: ZoneActionDrop, Reason: "Guest clients cannot reach LAN clients"},
		{Source: ZoneGuest, Destination: ZoneDocker, Action: ZoneActionDrop, Reason: "Guest clients cannot reach Docker services"},
		{Source: ZoneLAN, Destination: ZoneGuest, Action: ZoneActionDrop, Reason: "LAN clients do not initiate connections to Guest clients by default"},
		{Source: ZoneDocker, Destination: ZoneGuest, Action: ZoneActionDrop, Reason: "containers cannot initiate connections to Guest clients"},
		{Source: ZoneWAN, Destination: ZoneLAN, Action: ZoneActionDrop, Reason: "unsolicited WAN traffic cannot reach LAN clients"},
		{Source: ZoneWAN, Destination: ZoneGuest, Action: ZoneActionDrop, Reason: "unsolicited WAN traffic cannot reach Guest clients"},
		{Source: ZoneWAN, Destination: ZoneDocker, Action: ZoneActionDrop, Reason: "Docker published ports require an explicit RouteForge port forward"},
	}
}

func DefaultFirewallOwnership() FirewallOwnership {
	return FirewallOwnership{
		OwnedTables: []string{"inet routeforge_filter", "ip routeforge_nat"},
		DockerMode:  "observe_only",
		ProhibitedOperations: []string{
			"flush ruleset",
			"modify Docker-owned tables or chains",
			"rewrite Docker networks or published ports",
		},
	}
}
