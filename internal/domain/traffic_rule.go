package domain

import "time"

type TrafficRuleFamily string

const (
	TrafficFamilyAny  TrafficRuleFamily = "any"
	TrafficFamilyIPv4 TrafficRuleFamily = "ipv4"
	TrafficFamilyIPv6 TrafficRuleFamily = "ipv6"
)

func (f TrafficRuleFamily) Valid() bool {
	return f == TrafficFamilyAny || f == TrafficFamilyIPv4 || f == TrafficFamilyIPv6
}

type TrafficRuleProtocol string

const (
	TrafficProtocolAny  TrafficRuleProtocol = "any"
	TrafficProtocolTCP  TrafficRuleProtocol = "tcp"
	TrafficProtocolUDP  TrafficRuleProtocol = "udp"
	TrafficProtocolICMP TrafficRuleProtocol = "icmp"
)

func (p TrafficRuleProtocol) Valid() bool {
	return p == TrafficProtocolAny || p == TrafficProtocolTCP || p == TrafficProtocolUDP || p == TrafficProtocolICMP
}

type TrafficRuleAction string

const (
	TrafficActionAccept TrafficRuleAction = "accept"
	TrafficActionDrop   TrafficRuleAction = "drop"
	TrafficActionReject TrafficRuleAction = "reject"
)

func (a TrafficRuleAction) Valid() bool {
	return a == TrafficActionAccept || a == TrafficActionDrop || a == TrafficActionReject
}

const ZoneDevice ZoneID = "device"

type TrafficRule struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Enabled         bool                `json:"enabled"`
	Priority        int                 `json:"priority"`
	Family          TrafficRuleFamily   `json:"family"`
	Protocol        TrafficRuleProtocol `json:"protocol"`
	SourceZone      ZoneID              `json:"sourceZone"`
	SourceCIDR      string              `json:"sourceCidr,omitempty"`
	SourcePort      uint16              `json:"sourcePort,omitempty"`
	DestinationZone ZoneID              `json:"destinationZone"`
	DestinationCIDR string              `json:"destinationCidr,omitempty"`
	DestinationPort uint16              `json:"destinationPort,omitempty"`
	Action          TrafficRuleAction   `json:"action"`
	CreatedAt       time.Time           `json:"createdAt"`
	UpdatedAt       time.Time           `json:"updatedAt"`
}

type TrafficRuleRequest struct {
	Name            string              `json:"name"`
	Enabled         bool                `json:"enabled"`
	Priority        int                 `json:"priority"`
	Family          TrafficRuleFamily   `json:"family"`
	Protocol        TrafficRuleProtocol `json:"protocol"`
	SourceZone      ZoneID              `json:"sourceZone"`
	SourceCIDR      string              `json:"sourceCidr,omitempty"`
	SourcePort      uint16              `json:"sourcePort,omitempty"`
	DestinationZone ZoneID              `json:"destinationZone"`
	DestinationCIDR string              `json:"destinationCidr,omitempty"`
	DestinationPort uint16              `json:"destinationPort,omitempty"`
	Action          TrafficRuleAction   `json:"action"`
}
