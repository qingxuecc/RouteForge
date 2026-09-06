package security

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
)

func hexDigest(value string) ([]byte, error) { return hex.DecodeString(value) }

func constantTimeToken(expected []byte, token string) bool {
	actual := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(expected, actual[:]) == 1
}
