// Package middleware holds HTTP wrappers that run in front of the handlers.
package middleware

import (
	"log"
	"net/http"
	"time"
)

// statusWriter remembers the status code the handler chose.
// http.ResponseWriter does not let us read the code back, and the log
// line is written after the handler returns, so we need our own copy.
type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

// WriteHeader records the code and forwards it.
// A second call is ignored, matching net/http: the first status wins.
func (s *statusWriter) WriteHeader(code int) {
	if s.wrote {
		return
	}
	s.status = code
	s.wrote = true
	s.ResponseWriter.WriteHeader(code)
}

// Write sends the body. If the handler never set a status, the real
// server would answer 200, so the log should say 200 too.
func (s *statusWriter) Write(b []byte) (int, error) {
	if !s.wrote {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.Server reach the original ResponseWriter.
// The server type-asserts optional interfaces such as Flusher. Those
// checks follow Unwrap. Without this method the logging wrapper would
// hide them.
func (s *statusWriter) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// Logging writes one line per request: method, path, status, duration.
// The body is left out of the log. A book title is harmless, but a later
// field might not be, and large bodies would flood the terminal.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start))
	})
}
