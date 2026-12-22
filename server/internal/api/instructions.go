// server/internal/api/instructions.go
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/runs"
)

type createInstructionRequest struct {
	ActionID   uuid.UUID `json:"action_id"`
	Text       string    `json:"text"`
	AuthorName string    `json:"author_name"`
}

type seqResponse struct {
	Seq int64 `json:"seq"`
}

func (s *Server) createInstruction(w http.ResponseWriter, r *http.Request) {
	// 1–2. Which run, and is this caller an editor or owner?
	runID, ok := parseRunID(w, r)
	if !ok {
		return
	}
	role, ok := s.authorize(w, r, runID, auth.RoleEditor)
	if !ok {
		return
	}

	// 3. Read the body.
	var req createInstructionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	if req.ActionID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "missing_action_id", "action_id (a UUID) is required")
		return
	}

	// 4. Do the work.
	res, err := runs.AddInstruction(r.Context(), s.pool, runs.InstructionInput{
		RunID:      runID,
		ActionID:   req.ActionID,
		Text:       req.Text,
		AuthorName: req.AuthorName,
		AuthorRole: role,
	})

	// 5. Named errors → status codes.
	switch {
	case errors.Is(err, runs.ErrInvalidInstruction):
		writeError(w, http.StatusBadRequest, "invalid_text", err.Error())
		return
	case errors.Is(err, runs.ErrInvalidAuthor):
		writeError(w, http.StatusBadRequest, "invalid_author_name", err.Error())
		return
	case errors.Is(err, runs.ErrRunNotFound):
		writeError(w, http.StatusNotFound, "run_not_found", err.Error())
		return
	case errors.Is(err, runs.ErrRunFinished):
		writeError(w, http.StatusConflict, "run_finished", err.Error())
		return
	case errors.Is(err, runs.ErrInstructionLimit):
		writeError(w, http.StatusConflict, "instruction_limit", err.Error())
		return
	case errors.Is(err, runs.ErrInstructionBudget):
		writeError(w, http.StatusConflict, "instruction_budget", err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
		return
	}

	// 6. 201 for new, 200 for a retry.
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	writeJSON(w, status, seqResponse{Seq: res.Seq})
}