// server/internal/api/status.go
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/runs"
)

type statusRequest struct {
	ActionID uuid.UUID `json:"action_id"`
}

type statusResponse struct {
	Status string `json:"status"`
	Seq    *int64 `json:"seq"` // null when nothing changed
}

// changeStatus returns the handler for one action (pause, resume or cancel).
func (s *Server) changeStatus(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runID, ok := parseRunID(w, r)
		if !ok {
			return
		}
		role, ok := s.authorize(w, r, runID, auth.RoleEditor)
		if !ok {
			return
		}

		var req statusRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		if req.ActionID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "missing_action_id", "action_id (a UUID) is required")
			return
		}

		res, err := runs.ChangeStatus(r.Context(), s.pool, runs.ChangeInput{
			RunID:    runID,
			ActionID: req.ActionID,
			Action:   action,
			ByRole:   role,
		})
		switch {
		case errors.Is(err, runs.ErrRunNotFound):
			writeError(w, http.StatusNotFound, "run_not_found", err.Error())
			return
		case errors.Is(err, runs.ErrRunFinished):
			writeError(w, http.StatusConflict, "run_finished", err.Error())
			return
		case err != nil:
			writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, statusResponse{Status: res.Status, Seq: res.Seq})
	}
}