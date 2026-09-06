package domain

type WireGuardMode string

const (
	WireGuardRemoteAccess WireGuardMode = "remote_access"
	WireGuardSiteToSite   WireGuardMode = "site_to_site"
)

func (mode WireGuardMode) Valid() bool {
	return mode == WireGuardRemoteAccess || mode == WireGuardSiteToSite
}

type WireGuardPeer struct {
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	PublicKey              string   `json:"publicKey"`
	AllowedIPs             []string `json:"allowedIps"`
	Endpoint               string   `json:"endpoint,omitempty"`
	PersistentKeepalive    int      `json:"persistentKeepalive,omitempty"`
	PresharedKeyConfigured bool     `json:"presharedKeyConfigured"`
}

type WireGuardTunnel struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	Mode                 WireGuardMode   `json:"mode"`
	InterfaceName        string          `json:"interfaceName"`
	Addresses            []string        `json:"addresses"`
	ListenPort           uint16          `json:"listenPort"`
	PublicKey            string          `json:"publicKey"`
	PrivateKeyConfigured bool            `json:"privateKeyConfigured"`
	AllowedZones         []ZoneID        `json:"allowedZones"`
	Peers                []WireGuardPeer `json:"peers"`
}

// WireGuardTunnelRequest contains write-only secret fields. It must never be
// used as an API response or persisted in audit details.
type WireGuardTunnelRequest struct {
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	Mode          WireGuardMode          `json:"mode"`
	InterfaceName string                 `json:"interfaceName"`
	Addresses     []string               `json:"addresses"`
	ListenPort    uint16                 `json:"listenPort"`
	PrivateKey    string                 `json:"privateKey,omitempty"`
	AllowedZones  []ZoneID               `json:"allowedZones"`
	Peers         []WireGuardPeerRequest `json:"peers"`
}

type WireGuardPeerRequest struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	PublicKey           string   `json:"publicKey"`
	AllowedIPs          []string `json:"allowedIps"`
	Endpoint            string   `json:"endpoint,omitempty"`
	PersistentKeepalive int      `json:"persistentKeepalive,omitempty"`
	PresharedKey        string   `json:"presharedKey,omitempty"`
}

type WireGuardSecrets struct {
	PrivateKey    string            `json:"privateKey"`
	PresharedKeys map[string]string `json:"presharedKeys,omitempty"`
}

type WireGuardClientRequest struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	ClientAddresses     []string `json:"clientAddresses"`
	Endpoint            string   `json:"endpoint"`
	AllowedIPs          []string `json:"allowedIps"`
	PersistentKeepalive int      `json:"persistentKeepalive,omitempty"`
	UsePresharedKey     bool     `json:"usePresharedKey"`
}

type WireGuardClientConfig struct {
	PeerID    string `json:"peerId"`
	PublicKey string `json:"publicKey"`
	Config    string `json:"config"`
}
