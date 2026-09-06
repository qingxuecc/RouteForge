package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"

	"routeforge/internal/domain"
)

var ErrMasterKeyMismatch = errors.New("encrypted secret belongs to another master key")

type SecretEnvelope = domain.EncryptedSecret

type SecretStore struct {
	aead  cipherAEAD
	keyID string
}

type cipherAEAD interface {
	NonceSize() int
	Seal([]byte, []byte, []byte, []byte) []byte
	Open([]byte, []byte, []byte, []byte) ([]byte, error)
}

func NewSecretStore(key []byte) (*SecretStore, error) {
	if len(key) != chacha20poly1305.KeySize {
		return nil, fmt.Errorf("master key must be exactly %d bytes", chacha20poly1305.KeySize)
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(key)
	return &SecretStore{aead: aead, keyID: hex.EncodeToString(digest[:8])}, nil
}

func (s *SecretStore) KeyID() string { return s.keyID }

func (s *SecretStore) Seal(purpose string, plaintext []byte) (SecretEnvelope, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return SecretEnvelope{}, fmt.Errorf("generate secret nonce: %w", err)
	}
	sealed := s.aead.Seal(nil, nonce, plaintext, []byte(purpose))
	return SecretEnvelope{KeyID: s.keyID, Ciphertext: append(nonce, sealed...)}, nil
}

func (s *SecretStore) Open(purpose string, envelope SecretEnvelope) ([]byte, error) {
	if envelope.KeyID != s.keyID {
		return nil, ErrMasterKeyMismatch
	}
	if len(envelope.Ciphertext) < s.aead.NonceSize() {
		return nil, errors.New("encrypted secret is truncated")
	}
	nonce := envelope.Ciphertext[:s.aead.NonceSize()]
	plain, err := s.aead.Open(nil, nonce, envelope.Ciphertext[s.aead.NonceSize():], []byte(purpose))
	if err != nil {
		return nil, fmt.Errorf("decrypt secret: %w", err)
	}
	return plain, nil
}
