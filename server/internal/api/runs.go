// server/internal/api/runs.go
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/runs"

	"github.com/jackc/pgx/v5"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

type createRunRequest struct {
	ClientRequestID uuid.UUID `json:"client_request_id"`
	Goal            string    `json:"goal"`
}

type runJSON struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	Goal      string    `json:"goal"`
	LastSeq   int64     `json:"last_seq"`
	CreatedAt time.Time `json:"created_at"`
}

type linksJSON struct {
	Owner  string `json:"owner"`
	Editor string `json:"editor"`
	Viewer string `json:"viewer"`
}

type createRunResponse struct {
	Run   runJSON   `json:"run"`
	Links linksJSON `json:"links"`
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	code := bearerToken(r)
	if code == "" {
		writeError(w, http.StatusUnauthorized, "missing_invite_code",
			"send your invite code as: Authorization: Bearer <code>")
		return
	}

	var req createRunRequest
	body := http.MaxBytesReader(w, r.Body, 64<<10) // refuse bodies over 64 KB
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	if req.ClientRequestID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "missing_client_request_id",
			"client_request_id (a UUID) is required")
		return
	}

	res, err := runs.Create(r.Context(), s.pool, s.tokenSecret, runs.CreateInput{
		InviteCode:      code,
		ClientRequestID: req.ClientRequestID,
		Goal:            req.Goal,
	})
	switch {
	case errors.Is(err, runs.ErrInvalidInviteCode):
		writeError(w, http.StatusUnauthorized, "invalid_invite_code", err.Error())
		return
	case errors.Is(err, runs.ErrInvalidGoal):
		writeError(w, http.StatusBadRequest, "invalid_goal", err.Error())
		return
	case errors.Is(err, runs.ErrRequestIDReused):
		writeError(w, http.StatusConflict, "client_request_id_reused", err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
		return
	}

	status := http.StatusOK // a retry returns the existing run
	if res.Created {
		status = http.StatusCreated
	}
	id := res.Run.ID.String()
	writeJSON(w, status, createRunResponse{
		Run: runJSON{
			ID:        res.Run.ID,
			Status:    res.Run.Status,
			Goal:      res.Run.Goal,
			LastSeq:   res.Run.LastSeq,
			CreatedAt: res.Run.CreatedAt.Time,
		},
		Links: linksJSON{
			Owner:  "/r/" + id + "#k=" + res.Tokens.Owner,
			Editor: "/r/" + id + "#k=" + res.Tokens.Editor,
			Viewer: "/r/" + id + "#k=" + res.Tokens.Viewer,
		},
	})
}

type getRunResponse struct {
	Run  runJSON `json:"run"`
	Role string  `json:"role"` // the caller's role, so the UI knows which buttons to show
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	runID, ok := parseRunID(w, r)
	if !ok {
		return
	}
	role, ok := s.authorize(w, r, runID, auth.RoleViewer)
	if !ok {
		return
	}

	run, err := db.New(s.pool).GetRun(r.Context(), runID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "run_not_found", "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
		return
	}

	writeJSON(w, http.StatusOK, getRunResponse{
		Run: runJSON{
			ID:        run.ID,
			Status:    run.Status,
			Goal:      run.Goal,
			LastSeq:   run.LastSeq,
			CreatedAt: run.CreatedAt.Time,
		},
		Role: role,
	})
}