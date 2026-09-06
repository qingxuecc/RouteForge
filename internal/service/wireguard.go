package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/curve25519"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

type WireGuardRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	WireGuardSecretEnvelope(context.Context, string) (domain.EncryptedSecret, error)
	CreateWireGuardTunnel(context.Context, int64, domain.WireGuardTunnel, domain.EncryptedSecret) (int64, error)
	UpdateWireGuardTunnel(context.Context, int64, domain.WireGuardTunnel, domain.EncryptedSecret) (int64, error)
	DeleteWireGuardTunnel(context.Context, int64, string) (int64, error)
}

type WireGuardService struct {
	repository WireGuardRepository
	secrets    *security.SecretStore
	audit      AuditRecorder
}

func NewWireGuardService(repository WireGuardRepository, secrets *security.SecretStore, audit ...AuditRecorder) *WireGuardService {
	service := &WireGuardService{repository: repository, secrets: secrets}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *WireGuardService) List(ctx context.Context) (int64, []domain.WireGuardTunnel, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.WireGuardTunnels, err
}

func (s *WireGuardService) Create(ctx context.Context, generation int64, request domain.WireGuardTunnelRequest) (next int64, tunnel domain.WireGuardTunnel, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wireguard.create", "wireguard_tunnel", request.ID, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, tunnel, err
	}
	if snapshot.Generation != generation {
		return 0, tunnel, store.ErrGenerationConflict
	}
	for _, existing := range snapshot.WireGuardTunnels {
		if existing.ID == request.ID {
			return 0, tunnel, fmt.Errorf("WireGuard tunnel ID already exists")
		}
	}
	secretValues := domain.WireGuardSecrets{PrivateKey: request.PrivateKey, PresharedKeys: map[string]string{}}
	if secretValues.PrivateKey == "" {
		secretValues.PrivateKey, err = generateWireGuardPrivateKey()
		if err != nil {
			return 0, tunnel, err
		}
	}
	tunnel, err = buildWireGuardTunnel(request, secretValues.PrivateKey)
	if err != nil {
		return 0, tunnel, err
	}
	for _, peer := range request.Peers {
		if peer.PresharedKey != "" {
			if _, err := decodeWireGuardKey(peer.PresharedKey); err != nil {
				return 0, tunnel, fmt.Errorf("peer %s presharedKey: %w", peer.ID, err)
			}
			secretValues.PresharedKeys[peer.ID] = peer.PresharedKey
		}
	}
	applyPresharedKeyState(&tunnel, secretValues)
	if err := validateWireGuardTunnel(tunnel, snapshot); err != nil {
		return 0, tunnel, err
	}
	envelope, err := s.sealSecrets(tunnel.ID, secretValues)
	if err != nil {
		return 0, tunnel, err
	}
	next, resultErr = s.repository.CreateWireGuardTunnel(ctx, generation, tunnel, envelope)
	return next, tunnel, resultErr
}

func (s *WireGuardService) Update(ctx context.Context, generation int64, id string, request domain.WireGuardTunnelRequest) (next int64, tunnel domain.WireGuardTunnel, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wireguard.update", "wireguard_tunnel", id, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, tunnel, err
	}
	if snapshot.Generation != generation {
		return 0, tunnel, store.ErrGenerationConflict
	}
	if !containsWireGuardTunnel(snapshot.WireGuardTunnels, id) {
		return 0, tunnel, store.ErrNotFound
	}
	secretValues, err := s.openSecrets(ctx, id)
	if err != nil {
		return 0, tunnel, err
	}
	if request.PrivateKey != "" {
		secretValues.PrivateKey = request.PrivateKey
	}
	request.ID = id
	for _, peer := range request.Peers {
		if peer.PresharedKey != "" {
			if _, err := decodeWireGuardKey(peer.PresharedKey); err != nil {
				return 0, tunnel, fmt.Errorf("peer %s presharedKey: %w", peer.ID, err)
			}
			secretValues.PresharedKeys[peer.ID] = peer.PresharedKey
		}
	}
	for peerID := range secretValues.PresharedKeys {
		if !containsPeerRequest(request.Peers, peerID) {
			delete(secretValues.PresharedKeys, peerID)
		}
	}
	tunnel, err = buildWireGuardTunnel(request, secretValues.PrivateKey)
	if err != nil {
		return 0, tunnel, err
	}
	applyPresharedKeyState(&tunnel, secretValues)
	if err := validateWireGuardTunnel(tunnel, snapshot); err != nil {
		return 0, tunnel, err
	}
	envelope, err := s.sealSecrets(id, secretValues)
	if err != nil {
		return 0, tunnel, err
	}
	next, resultErr = s.repository.UpdateWireGuardTunnel(ctx, generation, tunnel, envelope)
	return next, tunnel, resultErr
}

func (s *WireGuardService) Delete(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "wireguard.delete", "wireguard_tunnel", id, generation, next, resultErr)
	}()
	return s.repository.DeleteWireGuardTunnel(ctx, generation, id)
}

// GenerateClient creates a peer and returns its private key only in the
// generated configuration. The private key is never persisted.
func (s *WireGuardService) GenerateClient(ctx context.Context, generation int64, tunnelID string, client domain.WireGuardClientRequest) (int64, domain.WireGuardClientConfig, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, domain.WireGuardClientConfig{}, err
	}
	var tunnel domain.WireGuardTunnel
	for _, candidate := range snapshot.WireGuardTunnels {
		if candidate.ID == tunnelID {
			tunnel = candidate
			break
		}
	}
	if tunnel.ID == "" {
		return 0, domain.WireGuardClientConfig{}, store.ErrNotFound
	}
	clientPrivate, err := generateWireGuardPrivateKey()
	if err != nil {
		return 0, domain.WireGuardClientConfig{}, err
	}
	privateBytes, _ := decodeWireGuardKey(clientPrivate)
	publicBytes, err := curve25519.X25519(privateBytes, curve25519.Basepoint)
	if err != nil {
		return 0, domain.WireGuardClientConfig{}, err
	}
	clientPublic := base64.StdEncoding.EncodeToString(publicBytes)
	psk := ""
	if client.UsePresharedKey {
		psk, err = generateWireGuardPrivateKey()
		if err != nil {
			return 0, domain.WireGuardClientConfig{}, err
		}
	}
	request := requestFromTunnel(tunnel)
	request.Peers = append(request.Peers, domain.WireGuardPeerRequest{
		ID: client.ID, Name: client.Name, PublicKey: clientPublic, AllowedIPs: client.ClientAddresses,
		PersistentKeepalive: client.PersistentKeepalive, PresharedKey: psk,
	})
	config, err := renderClientConfig(clientPrivate, psk, tunnel, client)
	if err != nil {
		return 0, domain.WireGuardClientConfig{}, err
	}
	next, _, err := s.Update(ctx, generation, tunnelID, request)
	if err != nil {
		return 0, domain.WireGuardClientConfig{}, err
	}
	return next, domain.WireGuardClientConfig{PeerID: client.ID, PublicKey: clientPublic, Config: config}, nil
}

func requestFromTunnel(tunnel domain.WireGuardTunnel) domain.WireGuardTunnelRequest {
	request := domain.WireGuardTunnelRequest{
		ID: tunnel.ID, Name: tunnel.Name, Mode: tunnel.Mode, InterfaceName: tunnel.InterfaceName,
		Addresses: append([]string(nil), tunnel.Addresses...), ListenPort: tunnel.ListenPort,
		AllowedZones: append([]domain.ZoneID(nil), tunnel.AllowedZones...),
	}
	for _, peer := range tunnel.Peers {
		request.Peers = append(request.Peers, domain.WireGuardPeerRequest{
			ID: peer.ID, Name: peer.Name, PublicKey: peer.PublicKey, AllowedIPs: append([]string(nil), peer.AllowedIPs...),
			Endpoint: peer.Endpoint, PersistentKeepalive: peer.PersistentKeepalive,
		})
	}
	return request
}

func renderClientConfig(privateKey, psk string, tunnel domain.WireGuardTunnel, client domain.WireGuardClientRequest) (string, error) {
	endpoint := strings.TrimSpace(client.Endpoint)
	if endpoint == "" || len(client.ClientAddresses) == 0 || len(client.AllowedIPs) == 0 {
		return "", fmt.Errorf("client endpoint, addresses, and AllowedIPs are required")
	}
	if containsControl(endpoint) {
		return "", fmt.Errorf("client endpoint contains control characters")
	}
	_, portValue, err := net.SplitHostPort(endpoint)
	if err != nil {
		return "", fmt.Errorf("client endpoint must include host and port")
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("client endpoint port is invalid")
	}
	for _, address := range client.ClientAddresses {
		if _, err := netip.ParsePrefix(address); err != nil {
			return "", fmt.Errorf("client address %q is invalid", address)
		}
	}
	for _, allowedIP := range client.AllowedIPs {
		if _, err := netip.ParsePrefix(allowedIP); err != nil {
			return "", fmt.Errorf("client AllowedIP %q is invalid", allowedIP)
		}
	}
	if client.PersistentKeepalive < 0 || client.PersistentKeepalive > 65535 {
		return "", fmt.Errorf("client persistent keepalive is invalid")
	}
	var result strings.Builder
	result.WriteString("[Interface]\nPrivateKey = " + privateKey + "\nAddress = " + strings.Join(client.ClientAddresses, ", ") + "\n\n[Peer]\n")
	result.WriteString("PublicKey = " + tunnel.PublicKey + "\n")
	if psk != "" {
		result.WriteString("PresharedKey = " + psk + "\n")
	}
	result.WriteString("AllowedIPs = " + strings.Join(client.AllowedIPs, ", ") + "\nEndpoint = " + endpoint + "\n")
	if client.PersistentKeepalive > 0 {
		result.WriteString(fmt.Sprintf("PersistentKeepalive = %d\n", client.PersistentKeepalive))
	}
	return result.String(), nil
}

func (s *WireGuardService) sealSecrets(id string, values domain.WireGuardSecrets) (domain.EncryptedSecret, error) {
	raw, err := json.Marshal(values)
	if err != nil {
		return domain.EncryptedSecret{}, err
	}
	return s.secrets.Seal("wireguard:"+id, raw)
}

func (s *WireGuardService) openSecrets(ctx context.Context, id string) (domain.WireGuardSecrets, error) {
	envelope, err := s.repository.WireGuardSecretEnvelope(ctx, id)
	if err != nil {
		return domain.WireGuardSecrets{}, err
	}
	raw, err := s.secrets.Open("wireguard:"+id, envelope)
	if err != nil {
		return domain.WireGuardSecrets{}, err
	}
	var values domain.WireGuardSecrets
	if err := json.Unmarshal(raw, &values); err != nil {
		return values, fmt.Errorf("decode WireGuard secrets: %w", err)
	}
	if values.PresharedKeys == nil {
		values.PresharedKeys = map[string]string{}
	}
	return values, nil
}

var wireGuardID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
var wireGuardInterface = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

func buildWireGuardTunnel(request domain.WireGuardTunnelRequest, privateKey string) (domain.WireGuardTunnel, error) {
	privateBytes, err := decodeWireGuardKey(privateKey)
	if err != nil {
		return domain.WireGuardTunnel{}, fmt.Errorf("privateKey: %w", err)
	}
	publicBytes, err := curve25519.X25519(privateBytes, curve25519.Basepoint)
	if err != nil {
		return domain.WireGuardTunnel{}, fmt.Errorf("derive WireGuard public key: %w", err)
	}
	tunnel := domain.WireGuardTunnel{
		ID: strings.TrimSpace(request.ID), Name: strings.TrimSpace(request.Name), Mode: request.Mode,
		InterfaceName: strings.TrimSpace(request.InterfaceName), Addresses: request.Addresses, ListenPort: request.ListenPort,
		PublicKey: base64.StdEncoding.EncodeToString(publicBytes), PrivateKeyConfigured: true,
		AllowedZones: request.AllowedZones, Peers: make([]domain.WireGuardPeer, 0, len(request.Peers)),
	}
	for _, peer := range request.Peers {
		tunnel.Peers = append(tunnel.Peers, domain.WireGuardPeer{
			ID: strings.TrimSpace(peer.ID), Name: strings.TrimSpace(peer.Name), PublicKey: peer.PublicKey,
			AllowedIPs: peer.AllowedIPs, Endpoint: strings.TrimSpace(peer.Endpoint), PersistentKeepalive: peer.PersistentKeepalive,
			PresharedKeyConfigured: peer.PresharedKey != "",
		})
	}
	return tunnel, nil
}

func validateWireGuardTunnel(tunnel domain.WireGuardTunnel, snapshot domain.ConfigSnapshot) error {
	if !wireGuardID.MatchString(tunnel.ID) || tunnel.Name == "" || !tunnel.Mode.Valid() || !wireGuardInterface.MatchString(tunnel.InterfaceName) || tunnel.ListenPort == 0 {
		return fmt.Errorf("WireGuard tunnel identity, mode, interface, or listen port is invalid")
	}
	for _, existing := range snapshot.WireGuardTunnels {
		if existing.ID != tunnel.ID && (existing.ListenPort == tunnel.ListenPort || existing.InterfaceName == tunnel.InterfaceName) {
			return fmt.Errorf("WireGuard listen port and interface name must be unique")
		}
	}
	if len(tunnel.Addresses) == 0 {
		return fmt.Errorf("WireGuard tunnel requires at least one address")
	}
	for _, address := range tunnel.Addresses {
		prefix, err := netip.ParsePrefix(address)
		if err != nil || prefix.Bits() == 0 {
			return fmt.Errorf("WireGuard address %q is invalid", address)
		}
	}
	allowedZones := make(map[domain.ZoneID]bool)
	for _, zone := range tunnel.AllowedZones {
		if zone != domain.ZoneLAN && zone != domain.ZoneGuest && zone != domain.ZoneDocker {
			return fmt.Errorf("WireGuard allowed Zone %q is invalid", zone)
		}
		allowedZones[zone] = true
	}
	seenPeer := map[string]bool{}
	var allowedPrefixes []netip.Prefix
	for _, peer := range tunnel.Peers {
		if !wireGuardID.MatchString(peer.ID) || peer.Name == "" || seenPeer[peer.ID] {
			return fmt.Errorf("WireGuard peer IDs and names must be present and unique")
		}
		seenPeer[peer.ID] = true
		if _, err := decodeWireGuardKey(peer.PublicKey); err != nil {
			return fmt.Errorf("peer %s publicKey: %w", peer.ID, err)
		}
		if peer.PersistentKeepalive < 0 || peer.PersistentKeepalive > 65535 {
			return fmt.Errorf("peer %s persistent keepalive is invalid", peer.ID)
		}
		if peer.Endpoint != "" {
			if _, _, err := net.SplitHostPort(peer.Endpoint); err != nil {
				return fmt.Errorf("peer %s endpoint must include host and port", peer.ID)
			}
		}
		if len(peer.AllowedIPs) == 0 {
			return fmt.Errorf("peer %s requires at least one AllowedIP", peer.ID)
		}
		for _, value := range peer.AllowedIPs {
			prefix, err := netip.ParsePrefix(value)
			if err != nil {
				return fmt.Errorf("peer %s has invalid AllowedIP %q", peer.ID, value)
			}
			for _, existing := range allowedPrefixes {
				if prefix.Overlaps(existing) {
					return fmt.Errorf("WireGuard peer AllowedIPs overlap")
				}
			}
			allowedPrefixes = append(allowedPrefixes, prefix)
			for _, segment := range snapshot.Segments {
				segmentPrefix, parseErr := netip.ParsePrefix(segment.IPv4CIDR)
				if parseErr == nil && prefix.Overlaps(segmentPrefix) {
					zone := domain.ZoneLAN
					if segment.Kind == domain.SegmentGuest {
						zone = domain.ZoneGuest
					}
					if !allowedZones[zone] {
						return fmt.Errorf("peer %s routes into unauthorized Zone %s", peer.ID, zone)
					}
				}
			}
		}
	}
	return nil
}

func generateWireGuardPrivateKey() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	key[0] &= 248
	key[31] &= 127
	key[31] |= 64
	return base64.StdEncoding.EncodeToString(key), nil
}

func decodeWireGuardKey(value string) ([]byte, error) {
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, fmt.Errorf("must be a base64-encoded 32-byte key")
	}
	return decoded, nil
}

func containsWireGuardTunnel(items []domain.WireGuardTunnel, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func containsPeerRequest(items []domain.WireGuardPeerRequest, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func applyPresharedKeyState(tunnel *domain.WireGuardTunnel, values domain.WireGuardSecrets) {
	for index := range tunnel.Peers {
		tunnel.Peers[index].PresharedKeyConfigured = values.PresharedKeys[tunnel.Peers[index].ID] != ""
	}
}
