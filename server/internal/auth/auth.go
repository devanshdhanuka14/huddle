// server/internal/auth/auth.go
package auth

import (
	"crypto/rand"
	"crypto/sha256"
)

// NewInviteCode returns a random, unguessable invite code like "inv_7KQ2…".
func NewInviteCode() string {
	return "inv_" + rand.Text()
}

// Hash returns the SHA-256 hash of s. Only hashes are stored, never the secret itself.
func Hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}