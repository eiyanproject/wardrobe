package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func create(t *testing.T, h http.Handler, body string) domain.Item {
	t.Helper()
	w := do(t, h, "POST", "/api/v1/items", body)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return decode[domain.Item](t, w)
}

func list(t *testing.T, h http.Handler, query string) []string {
	t.Helper()
	names := []string{}
	for _, i := range decode[struct{ Items []domain.Item }](t, do(t, h, "GET", "/api/v1/items"+query, "")).Items {
		names = append(names, i.Name)
	}
	return names
}

func TestItemLifecycle(t *testing.T) {
	h := New(testDeps(t))
	i := create(t, h, `{"type":"coat","colours":["grey"],"notes":"from Mum"}`)
	if i.Name != "Grey coat" || i.Slot != "outerwear" || i.Formality != 4 || i.Notes != "from Mum" {
		t.Fatalf("%+v", i)
	}
	at := fmt.Sprintf("/api/v1/items/%d", i.ID)

	i = decode[domain.Item](t, do(t, h, "PATCH", at, `{"favourite":true}`))
	if !i.Favourite || i.Notes != "from Mum" || !slices.Equal(i.Seasons, []string{"autumn", "winter"}) {
		t.Fatalf("a patch changed more than it said: %+v", i)
	}
	i = decode[domain.Item](t, do(t, h, "PATCH", at, `{"type":"sneakers","seasons":[]}`))
	if i.Slot != "shoes" || i.Formality != 4 || len(i.Seasons) != 0 {
		t.Fatalf("changing the type: %+v", i)
	}
	if i = decode[domain.Item](t, do(t, h, "PATCH", at, `{"retired":true}`)); i.RetiredAt == nil {
		t.Fatal("not retired")
	}
	if n := list(t, h, ""); len(n) != 0 {
		t.Fatalf("retired item is listed: %v", n)
	}
	if n := list(t, h, "?retired=1"); len(n) != 1 {
		t.Fatalf("%v", n)
	}
	if i = decode[domain.Item](t, do(t, h, "PATCH", at, `{"retired":false}`)); i.RetiredAt != nil {
		t.Fatal("still retired")
	}
	if w := do(t, h, "DELETE", at, ""); w.Code != 204 {
		t.Fatalf("%d", w.Code)
	}
	for _, m := range []string{"GET", "DELETE"} {
		if w := do(t, h, m, at, ""); w.Code != 404 {
			t.Errorf("%s after delete: %d", m, w.Code)
		}
	}
	if w := do(t, h, "PATCH", at, `{"favourite":true}`); w.Code != 404 {
		t.Errorf("patch after delete: %d", w.Code)
	}
}

func TestInvalidItemNamesFields(t *testing.T) {
	h := New(testDeps(t))
	w := do(t, h, "POST", "/api/v1/items", `{"type":"spaceship"}`)
	e := decode[errBody](t, w)
	if w.Code != 400 || e.Error.Code != "invalid" || e.Error.Fields["type"] == "" || e.Error.Fields["colours"] == "" {
		t.Fatalf("%d %+v", w.Code, e)
	}
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	if w := do(t, h, "PATCH", fmt.Sprintf("/api/v1/items/%d", i.ID), `{"colours":[]}`); w.Code != 400 {
		t.Fatalf("patch: %d", w.Code)
	}
}

func TestBadBodies(t *testing.T) {
	h := New(testDeps(t))
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"unknown field": {`{"type":"coat","colours":["grey"],"price":3}`, 400},
		"not json":      {`hello`, 400},
		"two values":    {`{"type":"coat","colours":["grey"]}{}`, 400},
		"empty":         {``, 400},
		"over 64 KB":    {`{"notes":"` + strings.Repeat("a", 65<<10) + `"}`, 413},
	} {
		if w := do(t, h, "POST", "/api/v1/items", c.body); w.Code != c.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := do(t, h, "GET", "/api/v1/items/abc", ""); w.Code != 404 {
		t.Errorf("odd id: %d", w.Code)
	}
}

func TestItemQuery(t *testing.T) {
	h := New(testDeps(t))
	create(t, h, `{"name":"a","type":"shirt","colours":["navy"]}`)
	create(t, h, `{"name":"b","type":"jeans","colours":["blue"]}`)
	create(t, h, `{"name":"c","type":"coat","colours":["navy"]}`)
	for q, want := range map[string][]string{
		"":                              {"c", "b", "a"},
		"?colour=navy&type=shirt,jeans": {"a"},
		"?slot=top,bottom":              {"b", "a"},
		"?style=smart":                  {"c", "a"},
		"?season=summer":                {"b", "a"},
		"?colour=pink":                  {},
	} {
		if got := list(t, h, q); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", q, got, want)
		}
	}
}

func TestLists(t *testing.T) {
	m := decode[map[string][]map[string]any](t, do(t, New(testDeps(t)), "GET", "/api/v1/lists", ""))
	for _, k := range []string{"types", "colours", "seasons", "occasions", "styles", "patterns", "times", "slots"} {
		if len(m[k]) == 0 || m[k][0]["id"] == "" || m[k][0]["label"] == nil {
			t.Errorf("%s: %v", k, m[k])
		}
	}
}

func TestSummaryCountsButNamesNothing(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	create(t, h, `{"name":"Secret hat","type":"hat","colours":["red"],"notes":"private"}`)
	if err := d.Files.Save("x.jpg", make([]byte, 123)); err != nil {
		t.Fatal(err)
	}
	w := do(t, h, "GET", "/api/v1/debug/summary", "")
	m := decode[map[string]any](t, w)
	if m["items"] != 1.0 || m["photo_bytes"] != 123.0 {
		t.Fatalf("%v", m)
	}
	if strings.Contains(w.Body.String(), "Secret") || strings.Contains(w.Body.String(), "private") {
		t.Fatal("it names things")
	}
	metrics := do(t, h, "GET", "/metrics", "").Body.String()
	if !strings.Contains(metrics, "wardrobe_items 1\n") || !strings.Contains(metrics, "wardrobe_photo_bytes 123\n") {
		t.Fatal("no gauges")
	}
}
