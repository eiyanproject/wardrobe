package httpapi

import (
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/eiyanproject/wardrobe/internal/store"
)

// The debug addresses are how Claude looks for bugs. They only read, and never
// return photos, item names or notes.
func (s *server) debugRoutes() {
	s.mux.HandleFunc("GET /api/v1/debug/summary", s.debugSummary)
	s.mux.HandleFunc("GET /api/v1/debug/errors", s.debugErrors)
	s.mux.HandleFunc("GET /api/v1/debug/errors/{request_id}", s.debugError)
}

func (s *server) debugSummary(w http.ResponseWriter, r *http.Request) {
	recent, err := s.Store.ErrorsSince(r.Context(), time.Now().Add(-24*time.Hour))
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"version":     s.Version,
		"uptime_s":    int(time.Since(s.started).Seconds()),
		"items":       0,
		"photo_bytes": 0,
		"tagger":      "not_set_up",
		"queue":       map[string]int{},
		"errors_24h":  recent,
		"heap_bytes":  mem.HeapInuse,
	})
}

func (s *server) debugErrors(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 1 || limit > 500 {
		limit = 50
	}
	rows, err := s.Store.Errors(r.Context(), limit)
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"errors": rows})
}

func (s *server) debugError(w http.ResponseWriter, r *http.Request) {
	row, err := s.Store.ErrorByRequest(r.Context(), r.PathValue("request_id"))
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeError(w, r, http.StatusNotFound, "not_found", "No error is stored for that request.")
	case err != nil:
		s.fail(w, r, "database", err)
	default:
		s.writeJSON(w, http.StatusOK, row)
	}
}
