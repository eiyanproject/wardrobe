package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestTelemetryBrowserError(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	w := do(t, h, "POST", "/api/v1/telemetry", `{"type":"error","message":"x is null","stack":"at y","page":"/wardrobe"}`)
	if w.Code != 204 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	rows, _ := d.Store.Errors(context.Background(), 10)
	if len(rows) != 1 || rows[0].Kind != "browser" || rows[0].Message != "x is null" || rows[0].Stack != "at y" || rows[0].Route != "/wardrobe" {
		t.Fatalf("%+v", rows)
	}
}

func TestTelemetryTiming(t *testing.T) {
	h := New(testDeps(t))
	if w := do(t, h, "POST", "/api/v1/telemetry", `{"type":"timing","page":"/items/:id","ms":250}`); w.Code != 204 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !strings.Contains(do(t, h, "GET", "/metrics", "").Body.String(), `wardrobe_page_load_seconds_count{page="/items/:id"} 1`) {
		t.Fatal("not measured")
	}
	if w := do(t, h, "POST", "/api/v1/telemetry", `{"type":"timing","page":"/items/8134","ms":250}`); w.Code != 400 {
		t.Fatalf("unknown page: %d", w.Code)
	}
}

func TestTelemetryLimits(t *testing.T) {
	d := testDeps(t)
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	h := New(d)
	const path = "/api/v1/telemetry"
	if w := do(t, h, "POST", path, `{"type":"error","message":"`+strings.Repeat("a", 17<<10)+`"}`); w.Code != 413 {
		t.Fatalf("big: %d", w.Code)
	}
	if w := do(t, h, "POST", path, `{"type":"party"}`); w.Code != 400 {
		t.Fatalf("unknown type: %d", w.Code)
	}
	for i := 2; i < 30; i++ {
		if w := do(t, h, "POST", path, `{"type":"error","message":"x"}`); w.Code != 204 {
			t.Fatalf("call %d: %d", i+1, w.Code)
		}
	}
	if w := do(t, h, "POST", path, `{"type":"error","message":"x"}`); w.Code != 429 {
		t.Fatalf("31st: %d", w.Code)
	}
	now = now.Add(time.Minute)
	if w := do(t, h, "POST", path, `{"type":"error","message":"x"}`); w.Code != 204 {
		t.Fatalf("a minute later: %d", w.Code)
	}
}
