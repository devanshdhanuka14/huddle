// server/internal/auth/auth_test.go
package auth

import (
	"testing"

	"github.com/google/uuid"
)

func TestDeriveToken(t *testing.T) {
	secret := []byte("test-secret-that-is-at-least-32-chars")
	run := uuid.MustParse("0193a2f1-0000-7000-8000-000000000001")

	editor := DeriveToken(secret, run, RoleEditor, 1)

	// Same inputs → same token (so retries return the same links).
	if DeriveToken(secret, run, RoleEditor, 1) != editor {
		t.Fatal("same inputs gave different tokens")
	}
	// Different role → different token (links are independent).
	if DeriveToken(secret, run, RoleViewer, 1) == editor {
		t.Fatal("viewer token equals editor token")
	}
	// New version → different token (this is how revoking works).
	if DeriveToken(secret, run, RoleEditor, 2) == editor {
		t.Fatal("version 2 token equals version 1 token")
	}
	// Different secret → different token (the secret is what protects it).
	if DeriveToken([]byte("another-secret-that-is-32-chars-long"), run, RoleEditor, 1) == editor {
		t.Fatal("a different secret gave the same token")
	}
}