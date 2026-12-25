// Package httpapi is the pages and the JSON API.
package httpapi

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/config"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
	"github.com/eiyanproject/wardrobe/internal/tagqueue"
)

type Deps struct {
	Store   *store.Store
	Files   photo.Files
	Cfg     config.Config
	Metrics *obs.Metrics
	Errors  *obs.Recorder
	Log     *slog.Logger
	Now     func() time.Time
	Version string
	Web     fs.FS           // the built frontend
	Tags    *tagqueue.Queue // nil: no automatic tagging
}

type server struct {
	Deps
	mux            *http.ServeMux
	started        time.Time
	telemetryLimit window
}

func New(d Deps) http.Handler { return newServer(d).handler() }

func newServer(d Deps) *server {
	s := &server{Deps: d, mux: http.NewServeMux(), started: time.Now()}
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	s.mux.Handle("GET /metrics", d.Metrics.Handler())
	s.mux.HandleFunc("POST /api/v1/telemetry", s.telemetry)
	s.debugRoutes()
	s.itemRoutes()
	s.photoRoutes()
	s.taggingRoutes()
	s.outfitRoutes()
	s.gauges()
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		s.writeError(w, r, http.StatusNotFound, "not_found", "There is nothing at this address.")
	})
	s.mux.HandleFunc("/", s.page)
	return s
}

func (s *server) handler() http.Handler {
	return obs.Observe(s.mux, s.Metrics, s.Log, func(w http.ResponseWriter, r *http.Request, p any, started bool) {
		s.Errors.Capture(r.Context(), "panic", fmt.Errorf("panic: %v", p))
		if !started {
			s.writeError(w, r, http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
		}
	})
}

func (s *server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	RequestID string            `json:"request_id"`
	Fields    map[string]string `json:"fields,omitempty"`
}

// writeError answers with plain words; the cause goes to the log, never here.
func (s *server) writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	s.writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: message, RequestID: obs.RequestID(r.Context())}})
}

// fail is for errors that are ours: record the cause, tell the person little.
func (s *server) fail(w http.ResponseWriter, r *http.Request, kind string, err error) {
	s.Errors.Capture(r.Context(), kind, err)
	s.writeError(w, r, http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}{"ok", s.Version})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{"database": "ok", "photos": "ok"}
	status, word := http.StatusOK, "ok"
	fail := func(name string, err error) {
		checks[name], status, word = "failed", http.StatusServiceUnavailable, "unavailable"
		s.Log.Error("not ready", "check", name, "err", err.Error())
	}
	if err := s.Store.Ping(r.Context()); err != nil {
		fail("database", err)
	}
	if err := writable(s.Files.Dir); err != nil {
		fail("photos", err)
	}
	if s.Tags != nil { // the app works without it, so this never makes it unready
		checks["tagger"] = s.taggerStatus(r.Context())
	}
	s.writeJSON(w, status, map[string]any{"status": word, "checks": checks})
}

func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".ready-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// page serves the frontend. Its own addresses (/wardrobe, /items/3) are not
// files, so they get index.html and the browser takes it from there.
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "This address cannot be used that way.")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if info, err := fs.Stat(s.Web, name); err != nil || info.IsDir() {
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	if strings.HasPrefix(name, "assets/") { // Vite puts a hash in these names
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	b, err := fs.ReadFile(s.Web, name)
	if err != nil {
		http.Error(w, "The pages are not built. Run scripts/check.sh web.", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, name, time.Time{}, strings.NewReader(string(b)))
}
