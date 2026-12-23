package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanup(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	upload(t, h, i.ID, "garment", "photo", "a.jpg", jpg(t))
	kept := names(t, d)
	for _, n := range []string{"orphan.jpg", "orphan_t.jpg", ".part-1", "fresh.jpg"} {
		if err := os.WriteFile(filepath.Join(d.Files.Dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Everything but fresh.jpg is two hours old.
	old := time.Now().Add(-2 * time.Hour)
	for _, n := range names(t, d) {
		if n != "fresh.jpg" {
			if err := os.Chtimes(filepath.Join(d.Files.Dir, n), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	removed, err := Cleanup(context.Background(), d.Store, d.Files, time.Now())
	if err != nil || removed != 3 {
		t.Fatalf("removed %d, %v", removed, err)
	}
	want := append(kept, "fresh.jpg")
	slices.Sort(want)
	if got := names(t, d); !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

// An empty or older database next to a full photo folder is a mistake, not
// a reason to delete the photos.
func TestCleanupKeepsPhotosTheDatabaseForgot(t *testing.T) {
	d := testDeps(t)
	if err := os.MkdirAll(d.Files.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, n := range []string{"a.jpg", "a_t.jpg", "b.jpg", "b_t.jpg", ".part-1"} {
		p := filepath.Join(d.Files.Dir, n)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := Cleanup(context.Background(), d.Store, d.Files, time.Now())
	if err == nil || removed != 1 {
		t.Fatalf("removed %d, %v", removed, err)
	}
	if got := names(t, d); len(got) != 4 {
		t.Fatalf("left %v", got)
	}
}

func TestCleanupReportsOnlySuccess(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	const metric = "wardrobe_cleanup_last_success_timestamp"
	d.Store.Close()
	d.cleanOnce(context.Background())
	if !strings.Contains(do(t, h, "GET", "/metrics", "").Body.String(), metric+" 0\n") {
		t.Fatal("a failed clean-up counted as done")
	}
	d = testDeps(t)
	h = New(d)
	d.cleanOnce(context.Background())
	if !strings.Contains(do(t, h, "GET", "/metrics", "").Body.String(), metric+" 1.") {
		t.Fatal("not reported")
	}
}

func TestNextRun(t *testing.T) {
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ now, want time.Time }{
		"just before": {time.Date(2026, 12, 23, 3, 59, 0, 0, tokyo), time.Date(2026, 12, 23, 4, 0, 0, 0, tokyo)},
		"just after":  {time.Date(2026, 12, 23, 4, 1, 0, 0, tokyo), time.Date(2026, 12, 24, 4, 0, 0, 0, tokyo)},
		"exactly":     {time.Date(2026, 12, 31, 4, 0, 0, 0, tokyo), time.Date(2027, 1, 1, 4, 0, 0, 0, tokyo)},
		// The clocks go forward on 28 March 2027: this day has 23 hours.
		"clock change": {time.Date(2027, 3, 27, 5, 0, 0, 0, paris), time.Date(2027, 3, 28, 4, 0, 0, 0, paris)},
	} {
		if got := nextRun(c.now); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestDebugPanicOnlyWhenAskedFor(t *testing.T) {
	d := testDeps(t)
	if w := do(t, New(d), "GET", "/api/v1/debug/panic", ""); w.Code != 404 {
		t.Fatalf("%d", w.Code)
	}
	d = testDeps(t)
	d.Cfg.DebugPanic = true
	if w := do(t, New(d), "GET", "/api/v1/debug/panic", ""); w.Code != 500 {
		t.Fatalf("%d", w.Code)
	}
}
