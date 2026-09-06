package security

import (
	"bytes"
	"testing"
)

func TestSecretStoreRoundTripBindsCiphertextToPurpose(t *testing.T) {
	store, err := NewSecretStore(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := store.Seal("wireguard:tunnel-1", []byte("private-key"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := store.Open("wireguard:tunnel-1", envelope)
	if err != nil || string(plain) != "private-key" {
		t.Fatalf("plain=%q error=%v", plain, err)
	}
	if _, err := store.Open("wireguard:tunnel-2", envelope); err == nil {
		t.Fatal("ciphertext was accepted for another resource")
	}
	envelope.Ciphertext[0] ^= 0xff
	if _, err := store.Open("wireguard:tunnel-1", envelope); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

func TestSecretStoreRejectsAnotherMasterKey(t *testing.T) {
	first, _ := NewSecretStore(bytes.Repeat([]byte{1}, 32))
	second, _ := NewSecretStore(bytes.Repeat([]byte{2}, 32))
	envelope, _ := first.Seal("pppoe:wan", []byte("password"))
	if first.KeyID() == second.KeyID() {
		t.Fatal("master key IDs collided")
	}
	if _, err := second.Open("pppoe:wan", envelope); err == nil {
		t.Fatal("envelope from another master key was accepted")
	}
}
