// server/internal/auth/auth.go
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"

	"github.com/google/uuid"
)

// NEW: the three share-link roles (must match the access_tokens.role CHECK).
const (
	RoleOwner  = "owner"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// RoleAtLeast reports whether role is at least as strong as min (viewer < editor < owner).
func RoleAtLeast(role, min string) bool {
	rank := map[string]int{RoleViewer: 1, RoleEditor: 2, RoleOwner: 3}
	return rank[role] >= rank[min] && rank[role] > 0
}


// NewInviteCode returns a random, unguessable invite code like "inv_7KQ2…".
func NewInviteCode() string {
	return "inv_" + rand.Text()
}

// Hash returns the SHA-256 hash of s. Only hashes are stored, never the secret itself.
func Hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// NEW: DeriveToken returns the share token for one role of one run.
// Same inputs always give the same token, so a retried create returns the same links.
// Without the secret, nobody can compute it.
func DeriveToken(secret []byte, runID uuid.UUID, role string, version int32) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "%s|%s|%d", runID, role, version)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}