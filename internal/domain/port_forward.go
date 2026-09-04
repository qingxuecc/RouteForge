package domain

import "time"

type TransportProtocol string

const (
	ProtocolTCP TransportProtocol = "tcp"
	ProtocolUDP TransportProtocol = "udp"
)

func (p TransportProtocol) Valid() bool {
	return p == ProtocolTCP || p == ProtocolUDP
}

type PortForward struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	WANInterfaceID string            `json:"wanInterfaceId"`
	Protocol       TransportProtocol `json:"protocol"`
	ExternalPort   uint16            `json:"externalPort"`
	TargetZone     ZoneID            `json:"targetZone"`
	TargetIP       string            `json:"targetIp"`
	TargetPort     uint16            `json:"targetPort"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

type PortForwardRequest struct {
	Name           string            `json:"name"`
	WANInterfaceID string            `json:"wanInterfaceId"`
	Protocol       TransportProtocol `json:"protocol"`
	ExternalPort   uint16            `json:"externalPort"`
	TargetZone     ZoneID            `json:"targetZone"`
	TargetIP       string            `json:"targetIp"`
	TargetPort     uint16            `json:"targetPort"`
}
