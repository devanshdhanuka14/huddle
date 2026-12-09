// server/internal/api/access.go
package api

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// parseRunID reads {id} from the URL path. On failure it writes 400 and returns ok=false.
func parseRunID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_run_id", "run id must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

// authorize checks the request's share token against this run and the minimum role.
// On failure it writes the error response and returns ok=false; the handler just returns.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request, runID uuid.UUID, minRole string) (string, bool) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing_token",
			"send the share token as: Authorization: Bearer <token>")
		return "", false
	}

	row, err := db.New(s.pool).GetActiveAccessToken(r.Context(), auth.Hash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_token", "token is invalid or revoked")
		return "", false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
		return "", false
	}

	if row.RunID != runID {
		writeError(w, http.StatusForbidden, "forbidden", "this token is for a different run")
		return "", false
	}
	if !auth.RoleAtLeast(row.Role, minRole) {
		writeError(w, http.StatusForbidden, "forbidden", "this action needs the "+minRole+" role")
		return "", false
	}
	return row.Role, true
}