package domain

// EncryptedSecret is opaque outside the trusted backend. Ciphertext includes
// the nonce; KeyID lets restore and startup checks reject the wrong key.
type EncryptedSecret struct {
	KeyID      string `json:"keyId"`
	Ciphertext []byte `json:"ciphertext"`
}
