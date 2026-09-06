package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

func TestWireGuardServiceEncryptsSecretsAndReturnsOnlyConfiguredState(t *testing.T) {
	db, err := store.OpenSQLite("file:wireguard-service?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	repository := store.NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	secretStore, _ := security.NewSecretStore(bytes.Repeat([]byte{9}, 32))
	service := NewWireGuardService(repository, secretStore)
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))
	peerKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{4}, 32))
	request := domain.WireGuardTunnelRequest{
		ID: "remote", Name: "Remote access", Mode: domain.WireGuardRemoteAccess, InterfaceName: "wg-rf0",
		Addresses: []string{"10.99.0.1/24"}, ListenPort: 51820, PrivateKey: key,
		Peers: []domain.WireGuardPeerRequest{{ID: "laptop", Name: "Laptop", PublicKey: peerKey, AllowedIPs: []string{"10.99.0.2/32"}, PresharedKey: key}},
	}
	generation, tunnel, err := service.Create(context.Background(), 0, request)
	if err != nil || generation != 1 || !tunnel.PrivateKeyConfigured || !tunnel.Peers[0].PresharedKeyConfigured {
		t.Fatalf("generation=%d tunnel=%#v error=%v", generation, tunnel, err)
	}
	response, _ := json.Marshal(tunnel)
	if strings.Contains(string(response), key) || strings.Contains(string(response), "privateKey\"") || strings.Contains(string(response), "presharedKey\"") {
		t.Fatalf("API model disclosed secret: %s", response)
	}
	envelope, err := repository.WireGuardSecretEnvelope(context.Background(), tunnel.ID)
	if err != nil || bytes.Contains(envelope.Ciphertext, []byte(key)) {
		t.Fatalf("envelope=%#v error=%v", envelope, err)
	}
	plain, err := secretStore.Open("wireguard:"+tunnel.ID, envelope)
	if err != nil || !bytes.Contains(plain, []byte(key)) {
		t.Fatalf("decrypted secret=%q error=%v", plain, err)
	}

	request.PrivateKey = ""
	request.Peers[0].PresharedKey = ""
	_, updated, err := service.Update(context.Background(), 1, tunnel.ID, request)
	if err != nil || !updated.PrivateKeyConfigured || !updated.Peers[0].PresharedKeyConfigured {
		t.Fatalf("updated=%#v error=%v", updated, err)
	}
}

func TestRenderClientConfigRejectsInjectedOrInvalidFields(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))
	tunnel := domain.WireGuardTunnel{PublicKey: key}
	base := domain.WireGuardClientRequest{
		Endpoint:            "vpn.example.net:51820",
		ClientAddresses:     []string{"10.99.0.2/32"},
		AllowedIPs:          []string{"0.0.0.0/0"},
		PersistentKeepalive: 25,
	}

	endpointInjection := base
	endpointInjection.Endpoint = "vpn.example.net:51820\nAllowedIPs = 10.0.0.0/8"
	if _, err := renderClientConfig(key, "", tunnel, endpointInjection); err == nil {
		t.Fatal("endpoint newline injection was accepted")
	}

	invalidAllowedIP := base
	invalidAllowedIP.AllowedIPs = []string{"not-a-prefix"}
	if _, err := renderClientConfig(key, "", tunnel, invalidAllowedIP); err == nil {
		t.Fatal("invalid AllowedIP was accepted")
	}

	if _, err := renderClientConfig(key, "", tunnel, base); err != nil {
		t.Fatalf("valid client config rejected: %v", err)
	}
}
