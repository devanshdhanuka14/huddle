// server/internal/api/api.go
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/runs"
)

// Server holds what every handler needs.
type Server struct {
	pool        *pgxpool.Pool
	tokenSecret []byte
	log         *slog.Logger
}

func New(pool *pgxpool.Pool, tokenSecret []byte, log *slog.Logger) *Server {
	return &Server{pool: pool, tokenSecret: tokenSecret, log: log}
}

// Routes maps each method + path to its handler, wrapped in request logging.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/runs", s.createRun)
	mux.HandleFunc("GET /api/v1/runs/{id}", s.getRun)
	mux.HandleFunc("GET /api/v1/runs/{id}/events", s.listEvents)
	mux.HandleFunc("POST /api/v1/runs/{id}/instructions", s.createInstruction)
	mux.HandleFunc("POST /api/v1/runs/{id}/pause", s.changeStatus(runs.ActionPause))
	mux.HandleFunc("POST /api/v1/runs/{id}/resume", s.changeStatus(runs.ActionResume))
	mux.HandleFunc("POST /api/v1/runs/{id}/cancel", s.changeStatus(runs.ActionCancel))
	mux.HandleFunc("GET /healthz", s.healthz)
	return s.logRequests(mux)
}

// Error responses always have the same shape (plan Section 8.1):
// {"error": {"code": "...", "message": "..."}}
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

// bearerToken reads "Authorization: Bearer <token>"; returns "" if missing.
func bearerToken(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}