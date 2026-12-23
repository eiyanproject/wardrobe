package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/store"
)

func TestPanicIsRecorded(t *testing.T) {
	s := newServer(testDeps(t))
	s.mux.HandleFunc("GET /api/v1/boom", func(http.ResponseWriter, *http.Request) { panic("the pantry is on fire") })
	h := s.handler()
	w := do(t, h, "GET", "/api/v1/boom", "")
	e := decode[errBody](t, w)
	if w.Code != 500 || e.Error.Code != "internal" || e.Error.Message != "Something went wrong. Try again." {
		t.Fatalf("%d %+v", w.Code, e)
	}
	if strings.Contains(w.Body.String(), "pantry") {
		t.Fatal("the cause was shown")
	}
	row := decode[store.ErrorRow](t, do(t, h, "GET", "/api/v1/debug/errors/"+e.Error.RequestID, ""))
	if row.Kind != "panic" || !strings.Contains(row.Message, "pantry") || !strings.Contains(row.Stack, "debug_test.go") || row.Route != "/api/v1/boom" {
		t.Fatalf("%+v", row)
	}
	if !strings.Contains(do(t, h, "GET", "/metrics", "").Body.String(), `wardrobe_errors_total{kind="panic"} 1`) {
		t.Fatal("not counted")
	}
	list := decode[struct{ Errors []store.ErrorRow }](t, do(t, h, "GET", "/api/v1/debug/errors", ""))
	if len(list.Errors) != 1 {
		t.Fatalf("%d in the list", len(list.Errors))
	}
}

func TestDebugErrorNotFound(t *testing.T) {
	if w := do(t, New(testDeps(t)), "GET", "/api/v1/debug/errors/nope", ""); w.Code != 404 {
		t.Fatalf("%d", w.Code)
	}
}

func TestDebugSummary(t *testing.T) {
	w := do(t, New(testDeps(t)), "GET", "/api/v1/debug/summary", "")
	m := decode[map[string]any](t, w)
	for _, k := range []string{"version", "uptime_s", "queue", "photo_bytes", "errors_24h", "items", "tagger"} {
		if _, ok := m[k]; !ok {
			t.Errorf("no %s in %v", k, m)
		}
	}
}
