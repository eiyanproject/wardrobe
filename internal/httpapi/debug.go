package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/eiyanproject/wardrobe/internal/store"
)

// The debug addresses are how Claude looks for bugs. They only read, and never
// return photos, item names or notes.
func (s *server) debugRoutes() {
	s.mux.HandleFunc("GET /api/v1/debug/summary", s.debugSummary)
	s.mux.HandleFunc("GET /api/v1/debug/errors", s.debugErrors)
	s.mux.HandleFunc("GET /api/v1/debug/errors/{request_id}", s.debugError)
	if s.Cfg.DebugPanic {
		s.mux.HandleFunc("GET /api/v1/debug/panic", func(http.ResponseWriter, *http.Request) {
			panic("a test panic, asked for with WARDROBE_DEBUG_PANIC")
		})
	}
}

func (s *server) debugSummary(w http.ResponseWriter, r *http.Request) {
	recent, err := s.Store.ErrorsSince(r.Context(), time.Now().Add(-24*time.Hour))
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	items, err := s.Store.CountItems(r.Context())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	bytes, err := s.Files.Bytes()
	if err != nil {
		s.fail(w, r, "photo", err)
		return
	}
	queue, err := s.Store.CountTagJobs(r.Context())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"version":     s.Version,
		"uptime_s":    int(time.Since(s.started).Seconds()),
		"items":       items,
		"photo_bytes": bytes,
		"tagger":      s.taggerStatus(r.Context()),
		"queue":       queue,
		"errors_24h":  recent,
		"heap_bytes":  mem.HeapInuse,
	})
}

// gauges are read when they are scraped, so they cannot drift.
func (s *server) gauges() {
	labelled := func(name, help string, labels prometheus.Labels, read func() (float64, error)) {
		s.Metrics.Registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help, ConstLabels: labels}, func() float64 {
			v, err := read()
			if err != nil {
				return math.NaN()
			}
			return v
		}))
	}
	gauge := func(name, help string, read func() (float64, error)) { labelled(name, help, nil, read) }
	for _, state := range store.JobStates {
		labelled("wardrobe_tag_jobs", "Photos by how far their tagging is.", prometheus.Labels{"state": state}, func() (float64, error) {
			n, err := s.Store.CountTagJobs(context.Background())
			return float64(n[state]), err
		})
	}
	gauge("wardrobe_items", "Items that are not retired.", func() (float64, error) {
		n, err := s.Store.CountItems(context.Background())
		return float64(n), err
	})
	gauge("wardrobe_photo_bytes", "Size of all stored photos.", func() (float64, error) {
		n, err := s.Files.Bytes()
		return float64(n), err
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
