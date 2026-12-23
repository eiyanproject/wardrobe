package obs

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/eiyanproject/wardrobe/internal/store"
)

type memStore struct {
	mu   sync.Mutex
	rows []store.ErrorRow
}

func (m *memStore) AddError(_ context.Context, r store.ErrorRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, r)
	return nil
}

func recorder(t *testing.T, dsn string) (*Recorder, *memStore, *Metrics) {
	t.Helper()
	st, m := &memStore{}, NewMetrics("v9", "c")
	r, err := NewRecorder(st, dsn, "v9", m, NewLogger(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	return r, st, m
}

type fullDisk struct{}

func (fullDisk) AddError(context.Context, store.ErrorRow) error { return errors.New("disk is full") }

func TestTheCauseIsInTheLog(t *testing.T) {
	var out bytes.Buffer
	rec, err := NewRecorder(fullDisk{}, "", "v", NewMetrics("v", "c"), NewLogger(&out))
	if err != nil {
		t.Fatal(err)
	}
	rec.Capture(context.Background(), "database", errors.New("table is locked"))
	rec.Capture(context.Background(), "browser", Report{Message: "Red beanie is undefined", Route: "/items/:id"})
	log := out.String()
	for _, want := range []string{"table is locked", `"kind":"database"`, "disk is full", `"kind":"browser"`, "/items/:id"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %s:\n%s", want, log)
		}
	}
	if strings.Contains(log, "beanie") { // a page's own text may name clothes
		t.Errorf("log has the browser's text:\n%s", log)
	}
}

func TestRecorderSendsToSentry(t *testing.T) {
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			body, _ = gzip.NewReader(r.Body)
		}
		b, _ := io.ReadAll(body)
		got <- string(b)
	}))
	defer srv.Close()
	rec, st, m := recorder(t, strings.Replace(srv.URL, "http://", "http://key@", 1)+"/1")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(_ http.ResponseWriter, r *http.Request) {
		rec.Capture(r.Context(), "database", errors.New("disk is slow"))
	})
	req := httptest.NewRequest("GET", "/things/8134?note=secretnote", nil)
	req.Header.Set("Cookie", "secretcookie")
	Observe(mux, m, NewLogger(io.Discard), nil).ServeHTTP(httptest.NewRecorder(), req)
	rec.Flush(3 * time.Second)

	select {
	case e := <-got:
		for _, want := range []string{"disk is slow", "/things/{id}", `"v9"`, `"database"`} {
			if !strings.Contains(e, want) {
				t.Errorf("envelope lacks %s", want)
			}
		}
		for _, private := range []string{"8134", "secretnote", "secretcookie", "192.0.2.1"} {
			if strings.Contains(e, private) {
				t.Errorf("envelope has %s", private)
			}
		}
	default:
		t.Fatal("nothing was sent")
	}
	if len(st.rows) != 1 || st.rows[0].Route != "/things/{id}" || st.rows[0].RequestID == "" || st.rows[0].Stack == "" {
		t.Fatalf("%+v", st.rows)
	}
	if n := testutil.ToFloat64(m.Errors.WithLabelValues("database")); n != 1 {
		t.Fatalf("counted %v", n)
	}
}

func TestRecorderSurvivesDeadSentry(t *testing.T) {
	srv := httptest.NewServer(nil)
	srv.Close()
	rec, st, _ := recorder(t, strings.Replace(srv.URL, "http://", "http://key@", 1)+"/1")
	start := time.Now()
	rec.Capture(context.Background(), "job", errors.New("x"))
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("held the caller for %v", d)
	}
	if len(st.rows) != 1 {
		t.Fatal("not stored")
	}
}

func TestEmptyDSNStoresOnly(t *testing.T) {
	rec, st, _ := recorder(t, "")
	rec.Capture(context.Background(), "job", errors.New("x"))
	rec.Flush(time.Second)
	if len(st.rows) != 1 {
		t.Fatal("not stored")
	}
}

func TestBadDSNIsAnError(t *testing.T) {
	if _, err := NewRecorder(&memStore{}, "not a dsn", "v", NewMetrics("v", "c"), NewLogger(io.Discard)); err == nil {
		t.Fatal("want an error")
	}
}

func TestUnknownKindIsNotALabel(t *testing.T) {
	rec, _, m := recorder(t, "")
	rec.Capture(context.Background(), "item 8134 broke", errors.New("x"))
	var b bytes.Buffer
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	_, _ = b.ReadFrom(w.Body)
	if strings.Contains(b.String(), "8134") {
		t.Fatal("any text can become a label")
	}
}
