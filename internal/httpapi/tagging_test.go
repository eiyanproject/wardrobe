package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/tagqueue"
)

type jobBody struct {
	ID       int64  `json:"id"`
	PhotoID  int64  `json:"photo_id"`
	State    string `json:"state"`
	Attempts int    `json:"attempts"`
	Tagger   string `json:"tagger"`
	Result   *tagqueue.Suggestion
}

type waitingBody struct {
	ID   int64    `json:"id"`
	Kind string   `json:"kind"`
	Job  *jobBody `json:"job"`
}

// tagging is a working app with a fake tagger. up false: it is not running.
func tagging(t *testing.T, up bool) (http.Handler, Deps) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.URL.Path == "/cutout" {
			_, _ = io.WriteString(w, "RIFF....WEBPVP8 ")
			return
		}
		_, _ = io.WriteString(w, `{"types":[{"id":"shirt","confidence":0.9}],"pattern":{"id":"plain","confidence":0.9}}`)
	}))
	t.Cleanup(s.Close)
	if !up {
		s.Close()
	}
	d := testDeps(t)
	d.Tags = tagqueue.New(d.Store, d.Files, tagqueue.Client{URL: s.URL}, d.Errors, d.Metrics, d.Log)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Tags.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return New(d), d
}

// jpgs are the photo and thumbnail files: a cut-out may or may not be there yet.
func jpgs(t *testing.T, d Deps) (out []string) {
	t.Helper()
	for _, n := range names(t, d) {
		if strings.HasSuffix(n, ".jpg") {
			out = append(out, n)
		}
	}
	return out
}

func wait(t *testing.T, h http.Handler, kind string) waitingBody {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	p, _ := m.CreateFormFile("photo", "x.jpg")
	_, _ = p.Write(jpg(t))
	m.Close()
	r := httptest.NewRequest("POST", "/api/v1/photos?kind="+kind, &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return decode[waitingBody](t, w)
}

func finished(t *testing.T, h http.Handler, id int64) jobBody {
	t.Helper()
	var j jobBody
	for range 300 {
		j = decode[jobBody](t, do(t, h, "GET", fmt.Sprintf("/api/v1/tag-jobs/%d", id), ""))
		if j.State == "done" || j.State == "failed" {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%+v", j)
	return j
}

func TestPhotoIsTaggedBeforeItsItemExists(t *testing.T) {
	h, d := tagging(t, true)
	p := wait(t, h, "garment")
	if p.Job == nil || p.Job.PhotoID != p.ID {
		t.Fatalf("%+v", p)
	}
	if j := finished(t, h, p.Job.ID); j.State != "done" || j.Result == nil || j.Result.Type != "shirt" || j.Tagger != "ok" {
		t.Fatalf("%+v", j)
	}
	waiting := func() []waitingBody {
		return decode[struct{ Photos []waitingBody }](t, do(t, h, "GET", "/api/v1/photos", "")).Photos
	}
	if w := waiting(); len(w) != 1 || w[0].ID != p.ID || w[0].Kind != "garment" || w[0].Job == nil || w[0].Job.State != "done" {
		t.Errorf("coming back: %+v", w)
	}
	i := create(t, h, fmt.Sprintf(`{"type":"coat","colours":["grey"],"photos":[%d]}`, p.ID))
	if i.PhotoID == nil || *i.PhotoID != p.ID || len(waiting()) != 0 || len(jpgs(t, d)) != 2 {
		t.Errorf("%+v, %v", i, names(t, d))
	}
}

func TestSuggestionNeverChangesItem(t *testing.T) {
	h, _ := tagging(t, true)
	i := create(t, h, `{"type":"coat","colours":["grey"]}`)
	w := upload(t, h, i.ID, "label", "photo", "x.jpg", jpg(t))
	p := decode[waitingBody](t, w)
	if p.Job == nil {
		t.Fatalf("%s", w.Body)
	}
	finished(t, h, p.Job.ID)
	got := decode[domain.Item](t, do(t, h, "GET", fmt.Sprintf("/api/v1/items/%d", i.ID), ""))
	got.PhotoID, i.PhotoID = nil, nil
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(i)
	if string(a) != string(b) {
		t.Errorf("%s\n%s", a, b)
	}
}

func TestPhotosOfAnItem(t *testing.T) {
	h, d := tagging(t, true)
	one, two := wait(t, h, "garment"), wait(t, h, "garment")
	i := create(t, h, fmt.Sprintf(`{"type":"coat","colours":["grey"],"photos":[%d]}`, one.ID))
	at := fmt.Sprintf("/api/v1/items/%d", i.ID)
	got := decode[domain.Item](t, do(t, h, "PATCH", at, fmt.Sprintf(`{"photos":[%d]}`, two.ID)))
	if got.PhotoID == nil || *got.PhotoID != two.ID || len(jpgs(t, d)) != 2 {
		t.Errorf("%+v %v", got, names(t, d))
	}
	// The answer to the first Save was lost, so it is sent again.
	if w := do(t, h, "PATCH", at, fmt.Sprintf(`{"photos":[%d]}`, two.ID)); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
	for _, id := range []int64{one.ID, two.ID, 999} { // replaced, taken, never there
		w := do(t, h, "POST", "/api/v1/items", fmt.Sprintf(`{"type":"coat","colours":["grey"],"photos":[%d]}`, id))
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"photos"`) {
			t.Errorf("%d: %d %s", id, w.Code, w.Body)
		}
	}
	if n := decode[struct{ Items []domain.Item }](t, do(t, h, "GET", "/api/v1/items", "")).Items; len(n) != 1 {
		t.Errorf("%d items", len(n))
	}
	if w := do(t, h, "DELETE", fmt.Sprintf("/api/v1/photos/%d", two.ID), ""); w.Code != 404 {
		t.Errorf("deleted the photo of an item: %d", w.Code)
	}
}

func TestDeleteWaitingPhoto(t *testing.T) {
	h, d := tagging(t, true)
	p := wait(t, h, "label")
	at := fmt.Sprintf("/api/v1/photos/%d", p.ID)
	if w := do(t, h, "DELETE", at, ""); w.Code != 204 || len(names(t, d)) != 0 {
		t.Errorf("%d %v", w.Code, names(t, d))
	}
	if w := do(t, h, "DELETE", at, ""); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
	if w := do(t, h, "GET", fmt.Sprintf("/api/v1/tag-jobs/%d", p.Job.ID), ""); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}

func TestTryAgain(t *testing.T) {
	h, _ := tagging(t, true)
	p := wait(t, h, "garment")
	finished(t, h, p.Job.ID)
	w := do(t, h, "POST", fmt.Sprintf("/api/v1/photos/%d/tag", p.ID), "")
	if j := decode[jobBody](t, w); w.Code != 202 || j.ID != p.Job.ID || j.Attempts != 0 {
		t.Errorf("%d %+v", w.Code, j)
	}
	if finished(t, h, p.Job.ID).State != "done" {
		t.Error("not done again")
	}
	if w := do(t, h, "POST", "/api/v1/photos/999/tag", ""); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}

func TestTaggerDownIsNoTrouble(t *testing.T) {
	h, _ := tagging(t, false)
	p := wait(t, h, "garment")
	if j := decode[jobBody](t, do(t, h, "GET", fmt.Sprintf("/api/v1/tag-jobs/%d", p.Job.ID), "")); j.Tagger != "degraded" || j.State == "failed" {
		t.Errorf("%+v", j)
	}
	create(t, h, fmt.Sprintf(`{"type":"coat","colours":["grey"],"photos":[%d]}`, p.ID))
	w := do(t, h, "GET", "/readyz", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"tagger":"degraded"`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	b := do(t, h, "GET", "/api/v1/debug/summary", "").Body.String()
	if !strings.Contains(b, `"tagger":"degraded"`) || !strings.Contains(b, `"queued":`) {
		t.Error(b)
	}
	if m := do(t, h, "GET", "/metrics", "").Body.String(); !strings.Contains(m, `wardrobe_tag_jobs{state="failed"} 0`) || !strings.Contains(m, "wardrobe_tag_duration_seconds_count 0") {
		t.Error("the metrics are not there")
	}
}

func TestWithoutATagger(t *testing.T) {
	h := New(testDeps(t))
	p := wait(t, h, "garment")
	if p.Job != nil {
		t.Errorf("%+v", p.Job)
	}
	if w := do(t, h, "POST", fmt.Sprintf("/api/v1/photos/%d/tag", p.ID), ""); w.Code != 503 {
		t.Errorf("%d", w.Code)
	}
	if b := do(t, h, "GET", "/readyz", "").Body.String(); strings.Contains(b, "degraded") {
		t.Error(b)
	}
}

func TestCleanupOfWaitingPhotos(t *testing.T) {
	h, d := tagging(t, true)
	p := wait(t, h, "garment")
	finished(t, h, p.Job.ID)
	if _, err := Cleanup(context.Background(), d.Store, d.Files, time.Now().Add(6*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(names(t, d)) != 2 {
		t.Error("removed after 6 days")
	}
	removed, err := Cleanup(context.Background(), d.Store, d.Files, time.Now().Add(8*24*time.Hour))
	if err != nil || removed != 2 || len(names(t, d)) != 0 {
		t.Errorf("%d %v %v", removed, err, names(t, d))
	}
}

func cutoutOf(t *testing.T, h http.Handler, item int64, not *int64) domain.Item {
	t.Helper()
	for range 300 {
		i := decode[domain.Item](t, do(t, h, "GET", fmt.Sprintf("/api/v1/items/%d", item), ""))
		if i.CutoutID != nil && (not == nil || *i.CutoutID != *not) {
			return i
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no cut-out")
	return domain.Item{}
}

func TestItemGetsACutout(t *testing.T) {
	h, d := tagging(t, true)
	p := wait(t, h, "garment")
	at := "/api/v1/items/1"
	i := create(t, h, fmt.Sprintf(`{"type":"coat","colours":["grey"],"photos":[%d]}`, p.ID))
	i = cutoutOf(t, h, i.ID, nil)
	w := do(t, h, "GET", fmt.Sprintf("/api/v1/photos/%d", *i.CutoutID), "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || !strings.HasPrefix(w.Body.String(), "RIFF") {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	for _, plain := range []bool{true, false} {
		if got := decode[domain.Item](t, do(t, h, "PATCH", at, fmt.Sprintf(`{"plain_photo":%v}`, plain))); got.PlainPhoto != plain || got.CutoutID == nil {
			t.Errorf("%+v", got)
		}
	}
	// A new photo of a saved item, which is not tagged, gets one as well.
	upload(t, h, i.ID, "garment", "photo", "x.jpg", jpg(t))
	cutoutOf(t, h, i.ID, i.CutoutID)
	if n := names(t, d); len(n) != 3 { // photo, thumbnail, cut-out
		t.Errorf("%v", n)
	}
	if removed, err := Cleanup(context.Background(), d.Store, d.Files, time.Now().Add(48*time.Hour)); err != nil || removed != 0 {
		t.Errorf("the clean-up took %d, %v", removed, err)
	}
	do(t, h, "DELETE", at, "")
	if n := names(t, d); len(n) != 0 {
		t.Errorf("left after deleting: %v", n)
	}
}

func TestSaveSentAgainMakesOneItem(t *testing.T) {
	h, _ := tagging(t, true)
	p := wait(t, h, "garment")
	send := func(name string) domain.Item {
		w := do(t, h, "POST", "/api/v1/items", fmt.Sprintf(`{"key":"abc123","name":%q,"type":"coat","colours":["grey"],"photos":[%d]}`, name, p.ID))
		if w.Code != 201 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return decode[domain.Item](t, w)
	}
	one := send("Coat")
	two := send("Grey coat") // changed before trying again
	if one.ID != two.ID || two.Name != "Grey coat" || two.PhotoID == nil || *two.PhotoID != p.ID {
		t.Errorf("%+v\n%+v", one, two)
	}
	do(t, h, "DELETE", fmt.Sprintf("/api/v1/items/%d", one.ID), "")
	for range 2 { // without a key every one is new
		create(t, h, `{"type":"coat","colours":["grey"]}`)
	}
	if n := decode[struct{ Items []domain.Item }](t, do(t, h, "GET", "/api/v1/items", "")).Items; len(n) != 2 {
		t.Errorf("%d items", len(n))
	}
	if w := do(t, h, "POST", "/api/v1/items", `{"key":"`+strings.Repeat("x", 65)+`","type":"coat","colours":["grey"]}`); w.Code != 400 {
		t.Errorf("%d", w.Code)
	}
}
