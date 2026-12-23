package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eiyanproject/wardrobe/internal/config"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
)

// testDeps is a working app in a temporary folder.
func testDeps(t *testing.T) Deps {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "wardrobe.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m := obs.NewMetrics("test", "abc")
	rec, err := obs.NewRecorder(st, "", "test", m, obs.NewLogger(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	return Deps{
		Store: st, Version: "test", Errors: rec,
		Cfg:     config.Config{DataDir: dir, Location: time.UTC},
		Metrics: m,
		Files:   photo.Files{Dir: filepath.Join(dir, "photos"), Free: func(string) (float64, error) { return 0.1, nil }},
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:     func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) },
		Web: fstest.MapFS{
			"index.html":    {Data: []byte("<title>Wardrobe</title>")},
			"assets/app.js": {Data: []byte("1")},
		},
	}
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, w.Body)
	}
	return v
}

type errBody struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		RequestID string            `json:"request_id"`
		Fields    map[string]string `json:"fields"`
	} `json:"error"`
}

func TestHealthz(t *testing.T) {
	w := do(t, New(testDeps(t)), "GET", "/healthz", "")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"ok","version":"test"}` {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadyz(t *testing.T) {
	if w := do(t, New(testDeps(t)), "GET", "/readyz", ""); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadyzFailsWhenDatabaseClosed(t *testing.T) {
	d := testDeps(t)
	d.Store.Close()
	w := do(t, New(d), "GET", "/readyz", "")
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"database":"failed"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadyzFailsWhenDataDirNotWritable(t *testing.T) {
	d := testDeps(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d.Files.Dir = file
	w := do(t, New(d), "GET", "/readyz", "")
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"photos":"failed"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestMetricsUseRouteTemplate(t *testing.T) {
	s := newServer(testDeps(t))
	s.mux.HandleFunc("GET /api/v1/stub/{id}", func(http.ResponseWriter, *http.Request) {})
	h := s.handler()
	do(t, h, "GET", "/api/v1/stub/8134", "")
	body := do(t, h, "GET", "/metrics", "").Body.String()
	if !strings.Contains(body, `wardrobe_requests_total{method="GET",route="/api/v1/stub/{id}",status="200"} 1`) {
		t.Fatalf("no templated route:\n%s", body)
	}
	if strings.Contains(body, "8134") {
		t.Fatal("an id became a label")
	}
	if !strings.Contains(body, `wardrobe_build_info{commit="abc",version="test"} 1`) {
		t.Fatal("no build info")
	}
}

func TestOddMethodDoesNotBecomeALabel(t *testing.T) {
	h := New(testDeps(t))
	do(t, h, "BREW", "/healthz", "")
	if strings.Contains(do(t, h, "GET", "/metrics", "").Body.String(), "BREW") {
		t.Fatal("any text can become a label")
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	w := do(t, New(testDeps(t)), "GET", "/api/v1/nope", "")
	e := decode[errBody](t, w)
	if w.Code != 404 || e.Error.Code != "not_found" || e.Error.RequestID == "" || e.Error.RequestID != w.Header().Get("X-Request-ID") {
		t.Fatalf("%d %+v %q", w.Code, e, w.Header().Get("X-Request-ID"))
	}
}

func TestUnknownPageServesApp(t *testing.T) {
	h := New(testDeps(t))
	for _, p := range []string{"/", "/wardrobe", "/items/3"} {
		w := do(t, h, "GET", p, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<title>Wardrobe") || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if w := do(t, h, "GET", "/assets/app.js", ""); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %v", w.Code, w.Header())
	}
	if w := do(t, h, "GET", "/assets/gone.js", ""); w.Code != 404 {
		t.Fatalf("missing asset: %d", w.Code)
	}
}
