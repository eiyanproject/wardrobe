package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/eiyanproject/wardrobe/internal/obs"
)

// screens are the page templates the browser may name.
var screens = []string{"/", "/wardrobe", "/items/new", "/items/:id", "/canvas", "/canvas/:id", "/outfits", "/status"}

const (
	telemetryBody      = 16 << 10
	telemetryPerMinute = 30
)

// window lets n calls through per minute.
type window struct {
	mu    sync.Mutex
	start time.Time
	n     int
}

func (l *window) allow(now time.Time, most int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= time.Minute {
		l.start, l.n = now, 0
	}
	l.n++
	return l.n <= most
}

// telemetry takes errors and page timings from the browser.
func (s *server) telemetry(w http.ResponseWriter, r *http.Request) {
	if !s.telemetryLimit.allow(s.Now(), telemetryPerMinute) {
		s.writeError(w, r, http.StatusTooManyRequests, "too_many", "Too many reports. Try again in a minute.")
		return
	}
	var in struct {
		Type, Message, Stack, Page string
		MS                         float64
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, telemetryBody)).Decode(&in); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			s.writeError(w, r, http.StatusRequestEntityTooLarge, "too_large", "That report is too large.")
			return
		}
		s.writeError(w, r, http.StatusBadRequest, "invalid", "That is not a valid report.")
		return
	}
	known := slices.Contains(screens, in.Page)
	switch {
	case in.Type == "error" && in.Message != "":
		if !known {
			in.Page = "other"
		}
		s.Errors.Capture(r.Context(), "browser", obs.Report{Message: in.Message, Stack: in.Stack, Route: in.Page})
	case in.Type == "timing" && known && in.MS >= 0:
		s.Metrics.PageLoad.WithLabelValues(in.Page).Observe(in.MS / 1000)
	default:
		s.writeError(w, r, http.StatusBadRequest, "invalid", "That is not a valid report.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
