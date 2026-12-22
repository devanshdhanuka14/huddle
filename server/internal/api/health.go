// server/internal/api/health.go
package api

import "net/http"

// healthz tells machines (Caddy, Docker) that the server is alive. No token needed.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}