package domain

type SegmentKind string

const (
	SegmentLAN   SegmentKind = "lan"
	SegmentGuest SegmentKind = "guest"
)

func (kind SegmentKind) Valid() bool {
	return kind == SegmentLAN || kind == SegmentGuest
}

type AttachmentMode string

const (
	AttachmentAccess AttachmentMode = "access"
	AttachmentTagged AttachmentMode = "tagged"
)

func (mode AttachmentMode) Valid() bool {
	return mode == AttachmentAccess || mode == AttachmentTagged
}

// SegmentAttachment connects a managed physical interface to one segment.
// Tagged attachments create an 802.1Q sub-interface; QinQ is intentionally
// outside the model.
type SegmentAttachment struct {
	InterfaceID string         `json:"interfaceId"`
	Mode        AttachmentMode `json:"mode"`
	VLANID      int            `json:"vlanId,omitempty"`
}

// NetworkSegment is the common routed-network model used by LAN and wired
// guest networks. The default LAN has ID "lan" and cannot be removed.
type NetworkSegment struct {
	ID                    string              `json:"id"`
	Name                  string              `json:"name"`
	Kind                  SegmentKind         `json:"kind"`
	BridgeName            string              `json:"bridgeName"`
	IPv4CIDR              string              `json:"ipv4Cidr"`
	DHCP                  DHCPConfig          `json:"dhcp"`
	Attachments           []SegmentAttachment `json:"attachments"`
	TakeoverConnectionIDs []string            `json:"takeoverConnectionIds,omitempty"`
}
