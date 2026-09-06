package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

type WANGroupMode string

const (
	WANGroupFailover WANGroupMode = "failover"
	WANGroupWeighted WANGroupMode = "weighted"
)

func (value WANGroupMode) Valid() bool { return value == WANGroupFailover || value == WANGroupWeighted }

type WANGroupMember struct {
	UplinkID string `json:"uplinkId"`
	Priority int    `json:"priority"`
	Weight   int    `json:"weight"`
}

type WANGroup struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Mode    WANGroupMode     `json:"mode"`
	Members []WANGroupMember `json:"members"`
}

type RoutingProtocol string

const (
	RoutingAny  RoutingProtocol = "any"
	RoutingTCP  RoutingProtocol = "tcp"
	RoutingUDP  RoutingProtocol = "udp"
	RoutingICMP RoutingProtocol = "icmp"
)

func (value RoutingProtocol) Valid() bool {
	return value == RoutingAny || value == RoutingTCP || value == RoutingUDP || value == RoutingICMP
}

type PortRange struct {
	Start uint16 `json:"start"`
	End   uint16 `json:"end"`
}

type RoutingPolicy struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Priority        int             `json:"priority"`
	SourceCIDR      string          `json:"sourceCidr,omitempty"`
	DestinationCIDR string          `json:"destinationCidr,omitempty"`
	Protocol        RoutingProtocol `json:"protocol"`
	SourcePort      *PortRange      `json:"sourcePort,omitempty"`
	DestinationPort *PortRange      `json:"destinationPort,omitempty"`
	UplinkID        string          `json:"uplinkId,omitempty"`
	WANGroupID      string          `json:"wanGroupId,omitempty"`
	Enabled         bool            `json:"enabled"`
}

func WANGroupMapName(id string) string {
	digest := sha256.Sum256([]byte(id))
	return "rfwg_" + hex.EncodeToString(digest[:6])
}

type WANBucket struct {
	Start    int
	End      int
	UplinkID string
}

// WANGroupBuckets deterministically maps 0..99 to currently active members.
// A nil active map treats every configured member as active.
func WANGroupBuckets(group WANGroup, active map[string]bool) []WANBucket {
	members := append([]WANGroupMember(nil), group.Members...)
	filtered := members[:0]
	for _, member := range members {
		if active == nil || active[member.UplinkID] {
			filtered = append(filtered, member)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if group.Mode == WANGroupFailover {
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].Priority == filtered[j].Priority {
				return filtered[i].UplinkID < filtered[j].UplinkID
			}
			return filtered[i].Priority < filtered[j].Priority
		})
		return []WANBucket{{Start: 0, End: 99, UplinkID: filtered[0].UplinkID}}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].UplinkID < filtered[j].UplinkID })
	total := 0
	for _, member := range filtered {
		total += member.Weight
	}
	if total <= 0 {
		return nil
	}
	result := make([]WANBucket, 0, len(filtered))
	start, cumulative := 0, 0
	for index, member := range filtered {
		cumulative += member.Weight
		end := cumulative*100/total - 1
		if index == len(filtered)-1 {
			end = 99
		}
		if end >= start {
			result = append(result, WANBucket{Start: start, End: end, UplinkID: member.UplinkID})
			start = end + 1
		}
	}
	return result
}
