package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// dressed is an app with a shirt, trousers and shoes (1, 2, 3) and a spare shirt (4).
func dressed(t *testing.T) (http.Handler, Deps) {
	t.Helper()
	d := testDeps(t)
	h := New(d)
	for _, b := range []string{
		`{"type":"shirt","colours":["white"]}`, `{"type":"chinos","colours":["navy"]}`,
		`{"type":"loafers","colours":["brown"]}`, `{"type":"shirt","colours":["blue"]}`,
	} {
		create(t, h, b)
	}
	return h, d
}

func keep(t *testing.T, h http.Handler, status int, body string) domain.Outfit {
	t.Helper()
	w := do(t, h, "POST", "/api/v1/outfits", body)
	if w.Code != status {
		t.Fatalf("%d, want %d: %s", w.Code, status, w.Body)
	}
	return decode[domain.Outfit](t, w)
}

func outfits(t *testing.T, h http.Handler) []domain.Outfit {
	t.Helper()
	return decode[struct{ Outfits []domain.Outfit }](t, do(t, h, "GET", "/api/v1/outfits", "")).Outfits
}

func itemIDs(o domain.Outfit) []int64 {
	out := []int64{}
	for _, p := range o.Pieces {
		out = append(out, p.ItemID)
	}
	slices.Sort(out)
	return out
}

const three = `{"pieces":[{"item_id":1},{"item_id":2},{"item_id":3}],"source":"picked"}`

func TestOutfitLifecycle(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, `{"name":" Friday ","source":"picked","pieces":[{"item_id":1,"x":0.4,"y":0.3,"scale":1.5,"layer":2},{"item_id":2}]}`)
	if o.Name != "Friday" || !o.Saved || o.Source != "picked" || len(o.Pieces) != 2 || o.LastWorn != "" {
		t.Fatalf("%+v", o)
	}
	p := o.Pieces[0]
	if p.Slot != "top" || *p.X != 0.4 || *p.Y != 0.3 || *p.Scale != 1.5 || *p.Layer != 2 || p.Item == nil || p.Item.Name != "White shirt" {
		t.Fatalf("%+v", p)
	}
	at := fmt.Sprintf("/api/v1/outfits/%d", o.ID)
	o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"name":"Monday"}`))
	if o.Name != "Monday" || *o.Pieces[0].X != 0.4 {
		t.Fatalf("a new name changed the rest: %+v", o)
	}
	o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"pieces":[{"item_id":4},{"item_id":3}]}`))
	if o.Name != "Monday" || !slices.Equal(itemIDs(o), []int64{3, 4}) {
		t.Fatalf("%+v", o)
	}
	if l := outfits(t, h); len(l) != 1 || l[0].Name != "Monday" {
		t.Fatalf("%+v", l)
	}
	if w := do(t, h, "DELETE", at, ""); w.Code != 204 {
		t.Fatal(w.Code)
	}
	for _, m := range []string{"GET", "PATCH", "DELETE"} {
		if w := do(t, h, m, at, `{}`); w.Code != 404 {
			t.Errorf("%s: %d", m, w.Code)
		}
	}
	if o = keep(t, h, 201, three); o.Name != "White shirt, Navy chinos" {
		t.Errorf("name of an unnamed outfit: %q", o.Name)
	}
}

func TestOutfitRefusals(t *testing.T) {
	h, _ := dressed(t)
	do(t, h, "PATCH", "/api/v1/items/4", `{"retired":true}`)
	for name, body := range map[string]string{
		"two shirts":     `{"source":"picked","pieces":[{"item_id":1},{"item_id":4}]}`,
		"twice the same": `{"source":"picked","pieces":[{"item_id":1},{"item_id":1}]}`,
		"retired":        `{"source":"picked","pieces":[{"item_id":4}]}`,
		"unknown":        `{"source":"picked","pieces":[{"item_id":99}]}`,
		"none":           `{"source":"picked","pieces":[]}`,
		"source":         `{"source":"stolen","pieces":[{"item_id":1}]}`,
		"long name":      `{"source":"picked","name":"` + strings.Repeat("a", 81) + `","pieces":[{"item_id":1}]}`,
	} {
		if w := do(t, h, "POST", "/api/v1/outfits", body); w.Code != 400 || decode[errBody](t, w).Error.Message == "" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(outfits(t, h)) != 0 {
		t.Error("something was stored")
	}
}

func TestOutfitKeepsARetiredPiece(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	do(t, h, "PATCH", "/api/v1/items/1", `{"retired":true}`)
	at := fmt.Sprintf("/api/v1/outfits/%d", o.ID)
	if w := do(t, h, "PATCH", at, `{"name":"Old","pieces":[{"item_id":1,"x":0.2},{"item_id":2},{"item_id":3}]}`); w.Code != 200 {
		t.Fatalf("an outfit with a retired piece cannot be edited: %s", w.Body)
	}
	if w := do(t, h, "POST", "/api/v1/wears", fmt.Sprintf(`{"outfit_id":%d}`, o.ID)); w.Code != 201 {
		t.Fatalf("nor worn: %s", w.Body)
	}
}

func TestPositionsAreLimited(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, `{"source":"picked","pieces":[{"item_id":1,"x":-3,"y":7,"scale":99,"layer":-1},{"item_id":2,"scale":0,"layer":400},{"item_id":3}]}`)
	a, b, c := o.Pieces[0], o.Pieces[1], o.Pieces[2]
	if *a.X != 0 || *a.Y != 1 || *a.Scale != 3 || *a.Layer != 0 || *b.Scale != 0.25 || *b.Layer != 20 {
		t.Errorf("%+v %+v", a, b)
	}
	if c.X != nil || c.Y != nil || c.Scale != nil || c.Layer != nil {
		t.Errorf("made up a place: %+v", c)
	}
}

func TestSavingTwiceIsOneOutfit(t *testing.T) {
	h, _ := dressed(t)
	a := keep(t, h, 201, three)
	b := keep(t, h, 200, `{"source":"picked","pieces":[{"item_id":3,"x":0.1},{"item_id":2},{"item_id":1}]}`)
	if a.ID != b.ID || len(outfits(t, h)) != 1 {
		t.Fatalf("%d %d", a.ID, b.ID)
	}
	if !slices.ContainsFunc(b.Pieces, func(p domain.Piece) bool { return p.X != nil && *p.X == 0.1 }) {
		t.Error("the later arrangement was lost")
	}
}

type wearBody struct {
	ID       int64  `json:"id"`
	OutfitID int64  `json:"outfit_id"`
	Date     string `json:"date"`
}

func wear(t *testing.T, h http.Handler, status int, body string) wearBody {
	t.Helper()
	w := do(t, h, "POST", "/api/v1/wears", body)
	if w.Code != status {
		t.Fatalf("%d, want %d: %s", w.Code, status, w.Body)
	}
	return decode[wearBody](t, w)
}

func wears(t *testing.T, h http.Handler, query string) []wearBody {
	t.Helper()
	return decode[struct{ Wears []wearBody }](t, do(t, h, "GET", "/api/v1/wears"+query, "")).Wears
}

func TestWearTwiceSameDay(t *testing.T) {
	h, _ := dressed(t)
	a := wear(t, h, 201, `{"item_ids":[1,2,3],"source":"suggested"}`)
	b := wear(t, h, 200, `{"item_ids":[3,1,2],"source":"suggested"}`)
	if a != b || a.Date != "2026-12-23" || len(outfits(t, h)) != 0 {
		t.Fatalf("%+v %+v", a, b)
	}
	c := wear(t, h, 201, fmt.Sprintf(`{"outfit_id":%d,"date":"2026-12-01"}`, a.OutfitID))
	if c.OutfitID != a.OutfitID || len(wears(t, h, "")) != 2 {
		t.Fatalf("%+v", c)
	}
	if o := keep(t, h, 201, three); o.ID != a.OutfitID || o.LastWorn != "2026-12-23" {
		t.Errorf("saving worn pieces made another outfit: %+v", o)
	}
	wear(t, h, 200, fmt.Sprintf(`{"outfit_id":%d}`, a.OutfitID))
	m := do(t, h, "GET", "/metrics", "").Body.String()
	if !strings.Contains(m, `wardrobe_outfits_worn_total{source="suggested"} 2`) || !strings.Contains(m, `wardrobe_outfits_worn_total{source="picked"} 0`) {
		t.Error("the count is wrong")
	}
}

func TestWearRefusals(t *testing.T) {
	h, _ := dressed(t)
	for name, body := range map[string]string{
		"tomorrow":      `{"item_ids":[1],"source":"picked","date":"2026-12-24"}`,
		"not a date":    `{"item_ids":[1],"source":"picked","date":"2026-02-30"}`,
		"nothing":       `{}`,
		"both":          `{"outfit_id":1,"item_ids":[1],"source":"picked"}`,
		"two shirts":    `{"item_ids":[1,4],"source":"picked"}`,
		"unknown item":  `{"item_ids":[77],"source":"picked"}`,
		"unknown place": `{"item_ids":[1],"source":"x"}`,
	} {
		if w := do(t, h, "POST", "/api/v1/wears", body); w.Code != 400 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := do(t, h, "POST", "/api/v1/wears", `{"outfit_id":9}`); w.Code != 404 {
		t.Errorf("unknown outfit: %d", w.Code)
	}
	if len(wears(t, h, "")) != 0 {
		t.Error("something was stored")
	}
}

func TestTodayIsInTheConfiguredZone(t *testing.T) {
	d := testDeps(t)
	d.Now = func() time.Time { return time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC) }
	d.Cfg.Location = time.FixedZone("JST", 9*3600)
	h := New(d)
	create(t, h, `{"type":"shirt","colours":["white"]}`)
	if w := wear(t, h, 201, `{"item_ids":[1],"source":"picked"}`); w.Date != "2026-12-24" {
		t.Errorf("%+v", w)
	}
}

func TestDeleteItemInOutfit(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	keep(t, h, 201, `{"source":"picked","pieces":[{"item_id":1}]}`)
	do(t, h, "DELETE", "/api/v1/items/1", "")
	l := outfits(t, h)
	if len(l) != 1 || l[0].ID != o.ID || !slices.Equal(itemIDs(l[0]), []int64{2, 3}) {
		t.Fatalf("%+v", l)
	}
}

func TestDeleteWornOutfitKeepsHistory(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	wear(t, h, 201, fmt.Sprintf(`{"outfit_id":%d,"date":"2026-12-22"}`, o.ID))
	do(t, h, "DELETE", fmt.Sprintf("/api/v1/outfits/%d", o.ID), "")
	if len(outfits(t, h)) != 0 {
		t.Error("still listed")
	}
	if len(wears(t, h, "?item=1")) != 1 || len(wears(t, h, "?item=4")) != 0 {
		t.Error("the history changed")
	}
	if s := suggestions(t, h, "?occasion=work&style=smart"); s.Outfits[0].Points.Rest == 15 {
		t.Error("the wear no longer counts")
	}
}

func TestEditingAWornOutfitKeepsHistory(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	at := fmt.Sprintf("/api/v1/outfits/%d", o.ID)
	wear(t, h, 201, fmt.Sprintf(`{"outfit_id":%d,"date":"2026-12-22"}`, o.ID))
	// Moving a piece is the same outfit; its history stays with it.
	if o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"pieces":[{"item_id":1,"x":0.1},{"item_id":2},{"item_id":3}]}`)); o.LastWorn != "2026-12-22" {
		t.Errorf("%+v", o)
	}
	o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"pieces":[{"item_id":4},{"item_id":2},{"item_id":3}]}`))
	if o.LastWorn != "" || len(wears(t, h, "?item=1")) != 1 || len(wears(t, h, "?item=4")) != 0 {
		t.Errorf("the other shirt was worn now: %+v", o)
	}
}

type suggested struct {
	Asked    struct{ Occasion, Style, Time, Season string }
	Style    string
	Missing  []string
	Fallback bool
	Outfits  []suggestedOutfit
}

type suggestedOutfit struct {
	Items     []domain.Item
	Points    struct{ Fit, Season, Colour, Rest, Extra, Total int }
	Reasons   []string
	WornToday bool `json:"worn_today"`
	Saved     bool
}

func suggestions(t *testing.T, h http.Handler, query string) suggested {
	t.Helper()
	w := do(t, h, "GET", "/api/v1/suggestions"+query, "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return decode[suggested](t, w)
}

func TestSuggestionsDefaults(t *testing.T) {
	h, _ := dressed(t)
	s := suggestions(t, h, "?occasion=work&style=smart")
	if s.Asked.Time != "morning" || s.Asked.Season != "winter" || s.Asked.Occasion != "work" || len(s.Outfits) != 1 || s.Style != "smart" {
		t.Fatalf("%+v", s)
	}
	for _, q := range []string{"?occasion=moon&style=smart", "?occasion=work&style=x", "?occasion=work&style=smart&time=noon", "?occasion=work&style=smart&season=dry", ""} {
		if w := do(t, h, "GET", "/api/v1/suggestions"+q, ""); w.Code != 400 {
			t.Errorf("%q: %d", q, w.Code)
		}
	}
}

func TestSuggestionsStayPutAfterWearing(t *testing.T) {
	h, _ := dressed(t)
	create(t, h, `{"type":"chinos","colours":["grey"]}`)
	q := "?occasion=work&style=smart"
	before := suggestions(t, h, q)
	var ids []string
	for _, i := range before.Outfits[0].Items {
		ids = append(ids, fmt.Sprint(i.ID))
	}
	wear(t, h, 201, `{"item_ids":[`+strings.Join(ids, ",")+`],"source":"suggested"}`)
	after := suggestions(t, h, q)
	if !after.Outfits[0].WornToday || before.Outfits[0].WornToday || after.Outfits[0].Points != before.Outfits[0].Points || after.Outfits[0].Items[0].ID != before.Outfits[0].Items[0].ID {
		t.Errorf("%+v\n%+v", before, after)
	}
}

func TestCheckOutfit(t *testing.T) {
	h, _ := dressed(t)
	w := do(t, h, "POST", "/api/v1/outfits/check", `{"item_ids":[1,2,3],"occasion":"work","style":"smart"}`)
	got := decode[struct {
		Points  struct{ Total int }
		Reasons []string
	}](t, w)
	if w.Code != 200 || got.Points.Total == 0 || len(got.Reasons) == 0 || len(outfits(t, h)) != 0 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, b := range []string{`{"item_ids":[],"occasion":"work","style":"smart"}`, `{"item_ids":[1,4],"occasion":"work","style":"smart"}`, `{"item_ids":[88],"occasion":"work","style":"smart"}`, `{"item_ids":[1],"occasion":"x","style":"smart"}`} {
		if w := do(t, h, "POST", "/api/v1/outfits/check", b); w.Code != 400 {
			t.Errorf("%s: %d", b, w.Code)
		}
	}
}

func TestDebugSuggestions(t *testing.T) {
	h, _ := dressed(t)
	w := do(t, h, "GET", "/api/v1/debug/suggestions?occasion=work&style=smart", "")
	got := decode[struct {
		Candidates []struct {
			ItemIDs []int64 `json:"item_ids"`
			Points  struct{ Total int }
		}
	}](t, w)
	if len(got.Candidates) != 2 || len(got.Candidates[0].ItemIDs) != 3 || got.Candidates[0].Points.Total == 0 {
		t.Fatalf("%s", w.Body)
	}
	if strings.Contains(w.Body.String(), "White shirt") {
		t.Error("names an item")
	}
}

func TestSuggestionsSpeed(t *testing.T) {
	d := testDeps(t)
	h := New(d)
	for n := range 500 {
		i := domain.Item{Type: domain.Types[n%len(domain.Types)].ID, Colours: []string{domain.Colours[n%len(domain.Colours)].ID}}
		if _, err := d.Store.CreateItem(t.Context(), i); err != nil {
			t.Fatal(err)
		}
	}
	var took []time.Duration
	for range 20 {
		start := time.Now()
		suggestions(t, h, "?occasion=everyday&style=smart")
		took = append(took, time.Since(start))
	}
	slices.Sort(took)
	if p95 := took[18]; p95 > 500*time.Millisecond {
		t.Errorf("p95 %s", p95)
	} else {
		t.Logf("p95 %s", p95)
	}
}

func TestTappingManyTimesAtOnce(t *testing.T) {
	h, _ := dressed(t)
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	for range 10 {
		for path, body := range map[string]string{"/api/v1/outfits": three, "/api/v1/wears": `{"item_ids":[1,2,3],"source":"picked"}`} {
			wg.Go(func() { codes <- do(t, h, "POST", path, body).Code })
		}
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != 200 && c != 201 {
			t.Errorf("%d", c)
		}
	}
	if len(outfits(t, h)) != 1 || len(wears(t, h, "")) != 1 {
		t.Errorf("%d outfits, %d wears", len(outfits(t, h)), len(wears(t, h, "")))
	}
}

func TestSavingWithoutPlacesKeepsTheArrangement(t *testing.T) {
	h, _ := dressed(t)
	keep(t, h, 201, `{"name":"Friday","source":"picked","pieces":[{"item_id":1,"x":0.2,"scale":2},{"item_id":2},{"item_id":3}]}`)
	if s := suggestions(t, h, "?occasion=work&style=smart"); !slices.ContainsFunc(s.Outfits, func(o suggestedOutfit) bool { return o.Saved }) {
		t.Error("the suggestion does not say it is saved")
	}
	if o := keep(t, h, 200, three); o.Name != "Friday" || o.Pieces[0].X == nil || *o.Pieces[0].X != 0.2 || *o.Pieces[0].Scale != 2 {
		t.Errorf("%+v", o.Pieces[0])
	}
}

func TestSwapWearSaveIsOneWear(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	at := fmt.Sprintf("/api/v1/outfits/%d", o.ID)
	wear(t, h, 201, `{"item_ids":[4,2,3],"source":"picked"}`)
	o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"pieces":[{"item_id":4},{"item_id":2},{"item_id":3}]}`))
	if o.LastWorn != "2026-12-23" {
		t.Errorf("saved after wearing, and not worn: %+v", o)
	}
	wear(t, h, 200, fmt.Sprintf(`{"outfit_id":%d}`, o.ID))
	if n := len(wears(t, h, "?item=4")); n != 1 {
		t.Errorf("worn %d times", n)
	}
	// Away and back again: the history comes back too.
	do(t, h, "PATCH", at, `{"pieces":[{"item_id":1},{"item_id":2},{"item_id":3}]}`)
	o = decode[domain.Outfit](t, do(t, h, "PATCH", at, `{"pieces":[{"item_id":4},{"item_id":2},{"item_id":3}]}`))
	if o.LastWorn != "2026-12-23" || len(wears(t, h, "")) != 1 {
		t.Errorf("%+v", o)
	}
}

func TestSavingADeletedOutfitListsItAgain(t *testing.T) {
	h, _ := dressed(t)
	o := keep(t, h, 201, three)
	wear(t, h, 201, fmt.Sprintf(`{"outfit_id":%d}`, o.ID))
	at := fmt.Sprintf("/api/v1/outfits/%d", o.ID)
	do(t, h, "DELETE", at, "")
	if w := do(t, h, "PATCH", at, `{"pieces":[{"item_id":1},{"item_id":2},{"item_id":3}]}`); w.Code != 200 || len(outfits(t, h)) != 1 {
		t.Errorf("%d, %d listed", w.Code, len(outfits(t, h)))
	}
}
