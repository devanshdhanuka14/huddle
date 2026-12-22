// server/internal/api/logging.go
package api

import (
	"net/http"
	"time"
)

// statusRecorder wraps the real ResponseWriter so we can see which status the handler sent.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

// logRequests writes one JSON log line per request, after the handler has finished.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r) // run the real handler

		s.log.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// internalError logs the real error for us and sends the user only a vague 500.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error",
		"method", r.Method,
		"path", r.URL.Path,
		"err", err.Error(),
	)
	writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
}