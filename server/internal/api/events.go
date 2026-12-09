// server/internal/api/events.go
package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

const maxEventsPage = 500

type eventJSON struct {
	RunID         uuid.UUID       `json:"run_id"`
	Seq           int64           `json:"seq"`
	Type          string          `json:"type"`
	SchemaVersion int32           `json:"schema_version"`
	Actor         json.RawMessage `json:"actor"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"created_at"`
}

type listEventsResponse struct {
	Events    []eventJSON `json:"events"`
	NextAfter int64       `json:"next_after"`
	HasMore   bool        `json:"has_more"`
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	// 1. Which run?
	runID, ok := parseRunID(w, r)
	if !ok {
		return
	}
	// 2. Bouncer: viewer or higher.
	if _, ok := s.authorize(w, r, runID, auth.RoleViewer); !ok {
		return
	}

	// 3. Read ?after= and ?limit= (both optional).
	after, ok := queryInt(w, r, "after", 0, 0, 1<<62)
	if !ok {
		return
	}
	limit, ok := queryInt(w, r, "limit", maxEventsPage, 1, maxEventsPage)
	if !ok {
		return
	}

	// 4. Ask for one extra row to learn whether there's more.
	rows, err := db.New(s.pool).ListEventsAfter(r.Context(), db.ListEventsAfterParams{
		RunID: runID,
		Seq:   after,
		Limit: int32(limit + 1),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
		return
	}

	// 5. Got the extra row? Then there's more; drop it.
	hasMore := len(rows) > int(limit)
	if hasMore {
		rows = rows[:limit]
	}

	// 6. Rows → JSON.
	resp := listEventsResponse{Events: make([]eventJSON, 0, len(rows)), NextAfter: after, HasMore: hasMore}
	for _, e := range rows {
		resp.Events = append(resp.Events, eventJSON{
			RunID:         e.RunID,
			Seq:           e.Seq,
			Type:          e.Type,
			SchemaVersion: e.SchemaVersion,
			Actor:         e.Actor,
			Payload:       e.Payload,
			CreatedAt:     e.CreatedAt.Time,
		})
		resp.NextAfter = e.Seq
	}
	writeJSON(w, http.StatusOK, resp)
}

// queryInt reads an optional whole number from the URL (?name=...).
// Missing → def. Not a number or outside [min, max] → writes 400 and returns ok=false.
func queryInt(w http.ResponseWriter, r *http.Request, name string, def, min, max int64) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < min || n > max {
		writeError(w, http.StatusBadRequest, "invalid_"+name,
			name+" must be a whole number from "+strconv.FormatInt(min, 10)+" to "+strconv.FormatInt(max, 10))
		return 0, false
	}
	return n, true
}