// server/internal/runs/create.go
package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/events"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// Placeholders until the real model is chosen in Week 3.
const (
	defaultModel  = "mock"
	promptVersion = "v1"
)

// Limits are the per-run caps (plan Section 5).
type Limits struct {
	MaxSteps     int   `json:"max_steps"`
	MaxToolCalls int   `json:"max_tool_calls"`
	MaxTokens    int64 `json:"max_tokens"`
}

var DefaultLimits = Limits{MaxSteps: 12, MaxToolCalls: 20, MaxTokens: 150_000}

var (
	ErrInvalidInviteCode = errors.New("invalid or disabled invite code")
	ErrInvalidGoal       = errors.New("goal must be 1 to 2000 characters")
	ErrRequestIDReused   = errors.New("client_request_id already used by a different invite code")
)

// CreateInput is what a caller needs to create a run.
type CreateInput struct {
	InviteCode      string
	ClientRequestID uuid.UUID
	Goal            string
}

// Tokens are the three share-link tokens of a run.
type Tokens struct {
	Owner, Editor, Viewer string
}

// CreateResult is the run plus its tokens. Created is false for a retry.
type CreateResult struct {
	Run     db.Run
	Tokens  Tokens
	Created bool
}

// Create makes a new run in one transaction, or returns the existing one
// if this client_request_id was already used (a retry).
func Create(ctx context.Context, pool *pgxpool.Pool, secret []byte, in CreateInput) (CreateResult, error) {
	goal := strings.TrimSpace(in.Goal)
	if n := utf8.RuneCountInString(goal); n < 1 || n > 2000 {
		return CreateResult{}, ErrInvalidGoal
	}

	var result CreateResult
	err := store.InTx(ctx, pool, func(q *db.Queries) error {
		// 1. The invite code must exist and be active.
		invite, err := q.GetInviteCodeByHash(ctx, auth.Hash(in.InviteCode))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && invite.DisabledAt.Valid) {
			return ErrInvalidInviteCode
		}
		if err != nil {
			return fmt.Errorf("look up invite code: %w", err)
		}

		// 2. Insert the run; no row back means this is a retry.
		limitsJSON, err := json.Marshal(DefaultLimits)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		run, err := q.CreateRun(ctx, db.CreateRunParams{
			ID:              id,
			Goal:            goal,
			Limits:          limitsJSON,
			Model:           defaultModel,
			PromptVersion:   promptVersion,
			InviteCodeID:    invite.ID,
			ClientRequestID: in.ClientRequestID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetRunByClientRequestID(ctx, in.ClientRequestID)
			if err != nil {
				return fmt.Errorf("load retried run: %w", err)
			}
			if existing.InviteCodeID != invite.ID {
				return ErrRequestIDReused
			}
			result = CreateResult{Run: existing, Tokens: deriveTokens(secret, existing.ID), Created: false}
			return nil
		}
		if err != nil {
			return fmt.Errorf("create run: %w", err)
		}

		// 3. Event seq 1: run_created.
		ev, err := events.Append(ctx, q, run.ID, events.RunCreated,
			events.Actor{Kind: "user", Name: invite.Label},
			map[string]any{
				"goal":           goal,
				"limits":         DefaultLimits,
				"model":          defaultModel,
				"prompt_version": promptVersion,
				"created_by":     invite.Label,
				"parent":         nil,
			})
		if err != nil {
			return err
		}
		run.LastSeq = ev.Seq

		// 4. Derive the three tokens and store only their hashes.
		tokens := deriveTokens(secret, run.ID)
		for _, t := range []struct{ role, token string }{
			{auth.RoleOwner, tokens.Owner},
			{auth.RoleEditor, tokens.Editor},
			{auth.RoleViewer, tokens.Viewer},
		} {
			err := q.CreateAccessToken(ctx, db.CreateAccessTokenParams{
				TokenHash:    auth.Hash(t.token),
				RunID:        run.ID,
				Role:         t.role,
				TokenVersion: 1,
			})
			if err != nil {
				return fmt.Errorf("store %s token: %w", t.role, err)
			}
		}

		result = CreateResult{Run: run, Tokens: tokens, Created: true}
		return nil
	})
	return result, err
}

// deriveTokens computes the version-1 tokens for all three roles.
func deriveTokens(secret []byte, runID uuid.UUID) Tokens {
	return Tokens{
		Owner:  auth.DeriveToken(secret, runID, auth.RoleOwner, 1),
		Editor: auth.DeriveToken(secret, runID, auth.RoleEditor, 1),
		Viewer: auth.DeriveToken(secret, runID, auth.RoleViewer, 1),
	}
}