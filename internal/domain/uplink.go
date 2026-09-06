package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

type UplinkType string

const (
	UplinkEthernet UplinkType = "ethernet"
	UplinkPPPoE    UplinkType = "pppoe"
)

func (value UplinkType) Valid() bool { return value == UplinkEthernet || value == UplinkPPPoE }

// Uplink is the public, secret-free representation of a WAN connection.
type Uplink struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Type               UplinkType `json:"type"`
	InterfaceID        string     `json:"interfaceId"`
	VLANID             int        `json:"vlanId,omitempty"`
	Username           string     `json:"username,omitempty"`
	PasswordConfigured bool       `json:"passwordConfigured"`
	ServiceName        string     `json:"serviceName,omitempty"`
	UsePeerDNS         bool       `json:"usePeerDns"`
	DNS                []string   `json:"dns,omitempty"`
	MTU                int        `json:"mtu"`
	MRU                int        `json:"mru"`
	Enabled            bool       `json:"enabled"`
	HealthTarget       string     `json:"healthTarget"`
}

type UplinkRequest struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Type         UplinkType `json:"type"`
	InterfaceID  string     `json:"interfaceId"`
	VLANID       int        `json:"vlanId,omitempty"`
	Username     string     `json:"username,omitempty"`
	Password     string     `json:"password,omitempty"`
	ServiceName  string     `json:"serviceName,omitempty"`
	UsePeerDNS   bool       `json:"usePeerDns"`
	DNS          []string   `json:"dns,omitempty"`
	MTU          int        `json:"mtu"`
	MRU          int        `json:"mru"`
	Enabled      bool       `json:"enabled"`
	HealthTarget string     `json:"healthTarget"`
}

type PPPoESecret struct {
	Password string `json:"password"`
}

func UplinkInterfaceName(uplink Uplink, parentIfName string) string {
	if uplink.Type == UplinkEthernet {
		return parentIfName
	}
	digest := sha256.Sum256([]byte(uplink.ID))
	return "rfw" + hex.EncodeToString(digest[:5])
}

func UplinkRoutingSlot(id string) int {
	digest := sha256.Sum256([]byte(id))
	return int(binary.BigEndian.Uint16(digest[:2]) % 10_000)
}
