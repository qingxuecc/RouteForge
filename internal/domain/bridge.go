package domain

// NetworkManagerConnection identifies a profile related to an observed
// bridge. Its keyfile path is intentionally not exposed through the API.
type NetworkManagerConnection struct {
	ID               string `json:"id"`
	UUID             string `json:"uuid"`
	Type             string `json:"type"`
	Device           string `json:"device,omitempty"`
	SnapshotEligible bool   `json:"snapshotEligible"`
}

type BridgeConflictSeverity string

const (
	BridgeConflictWarning BridgeConflictSeverity = "warning"
	BridgeConflictError   BridgeConflictSeverity = "error"
)

type BridgeConflict struct {
	Severity BridgeConflictSeverity `json:"severity"`
	Code     string                 `json:"code"`
	Resource string                 `json:"resource,omitempty"`
	Message  string                 `json:"message"`
}

type BridgeOwnership string

const (
	BridgeOwnershipExternal        BridgeOwnership = "external"
	BridgeOwnershipPendingTakeover BridgeOwnership = "pending_takeover"
	BridgeOwnershipRouteForge      BridgeOwnership = "routeforge"
)

// ObservedBridge is the read-only operating-system view used as the source for
// reverse modelling. Ports contain Linux interface names, not database IDs.
type ObservedBridge struct {
	IfName      string                     `json:"ifname"`
	MAC         string                     `json:"mac"`
	MTU         int                        `json:"mtu"`
	Addresses   []string                   `json:"addresses"`
	Ports       []ObservedBridgePort       `json:"ports"`
	Connections []NetworkManagerConnection `json:"connections"`
}

type ObservedBridgePort struct {
	IfName string `json:"ifname"`
	MAC    string `json:"mac"`
	MTU    int    `json:"mtu"`
}

type BridgeCandidate struct {
	Observed              ObservedBridge   `json:"observed"`
	Ownership             BridgeOwnership  `json:"ownership"`
	Adoptable             bool             `json:"adoptable"`
	ConfiguredSegmentID   string           `json:"configuredSegmentId,omitempty"`
	SuggestedSegment      NetworkSegment   `json:"suggestedSegment"`
	TakeoverConnectionIDs []string         `json:"takeoverConnectionIds,omitempty"`
	Conflicts             []BridgeConflict `json:"conflicts"`
}

// BridgeAdoptionRequest contains operator choices. Attachments and takeover
// connection IDs are always reconstructed server-side from fresh discovery.
type BridgeAdoptionRequest struct {
	SegmentID string      `json:"segmentId"`
	Name      string      `json:"name"`
	Kind      SegmentKind `json:"kind"`
	IPv4CIDR  string      `json:"ipv4Cidr"`
	DHCP      DHCPConfig  `json:"dhcp"`
}
