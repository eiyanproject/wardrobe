package tagqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
)

const shirt = `{"types":[{"id":"shirt","confidence":0.9},{"id":"polo","confidence":0.06},{"id":"dress_shirt","confidence":0.02}],"pattern":{"id":"checked","confidence":0.95}}`

type rig struct {
	*testing.T
	st    *store.Store
	files photo.Files
	q     *Queue
	calls atomic.Int32
	n     int
}

// newRig has a queue whose tagger is answer. nil: nothing listens there.
func newRig(t *testing.T, answer http.HandlerFunc) *rig {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r := &rig{T: t, st: st, files: photo.Files{Dir: filepath.Join(dir, "photos"), Free: func(string) (float64, error) { return 0, nil }}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/healthz" {
			return
		}
		r.calls.Add(1)
		answer(w, req)
	}))
	t.Cleanup(s.Close)
	if answer == nil {
		s.Close()
	}
	m := obs.NewMetrics("test", "")
	log := slog.New(slog.DiscardHandler)
	rec, err := obs.NewRecorder(st, "", "test", m, log)
	if err != nil {
		t.Fatal(err)
	}
	r.q = New(st, r.files, Client{URL: s.URL}, rec, m, log)
	r.q.DownWait, r.q.RetryWait = 50*time.Millisecond, 5*time.Millisecond
	return r
}

func says(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, body)
	}
}

// photo stores a navy square on white and asks for its tags.
func (r *rig) photo(kind string) store.TagJob {
	r.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 200, 200))
	draw.Draw(m, m.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(30, 30, 170, 170), image.NewUniform(color.RGBA{0x1F, 0x2A, 0x4D, 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		r.Fatal(err)
	}
	r.n++
	name := string(rune('a'+r.n)) + ".jpg"
	if err := r.files.Save(name, b.Bytes()); err != nil {
		r.Fatal(err)
	}
	p, _, err := r.st.AddPhoto(context.Background(), store.Photo{Kind: kind, File: name})
	if err != nil {
		r.Fatal(err)
	}
	j, err := r.st.QueueTagJob(context.Background(), p.ID)
	if err != nil {
		r.Fatal(err)
	}
	return j
}

func (r *rig) run() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.q.Run(ctx); close(done) }()
	stop = func() { cancel(); <-done }
	r.Cleanup(stop)
	return stop
}

func (r *rig) until(id int64, state string) store.TagJob {
	r.Helper()
	var j store.TagJob
	for range 300 {
		j, _ = r.st.TagJob(context.Background(), id)
		if j.State == state {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Fatalf("the job is %+v, not %s", j, state)
	return j
}

func suggestion(t *testing.T, j store.TagJob) Suggestion {
	t.Helper()
	var s Suggestion
	if err := json.Unmarshal(j.Result, &s); err != nil {
		t.Fatalf("%q %v", j.Result, err)
	}
	return s
}

func TestSuggestion(t *testing.T) {
	r := newRig(t, says(shirt))
	r.run()
	j := r.photo("garment")
	r.q.Wake()
	s := suggestion(t, r.until(j.ID, "done"))
	if s.Type != "shirt" || len(s.Types) != 3 || s.ConfirmType || s.Pattern != "checked" || s.Formality != 3 || s.Seasons == nil {
		t.Errorf("%+v", s)
	}
	if len(s.Colours) != 1 || s.Colours[0].ID != "navy" {
		t.Errorf("%+v", s.Colours)
	}
}

func TestLabelHasNoColours(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("kind") != "label" {
			t.Error(req.URL)
		}
		says(`{"pattern":{"id":"","confidence":0},"text":"SIZE M","size":"M","material":"cotton"}`)(w, req)
	})
	j := r.photo("label")
	r.run()
	if s := suggestion(t, r.until(j.ID, "done")); s.Size != "M" || s.Material != "cotton" || s.Text != "SIZE M" || len(s.Colours) != 0 || s.Type != "" {
		t.Errorf("%+v", s)
	}
}

func TestLowConfidenceIsEmpty(t *testing.T) {
	r := newRig(t, says(`{"types":[{"id":"shirt","confidence":0.5},{"id":"polo","confidence":0.4},{"id":"jacket","confidence":0.1}],"pattern":{"id":"checked","confidence":0.8}}`))
	j := r.photo("garment")
	r.run()
	if s := suggestion(t, r.until(j.ID, "done")); s.Type != "" || len(s.Types) != 3 || s.Pattern != "" || s.Formality != 0 {
		t.Errorf("%+v", s)
	}
}

func TestShoesAlwaysConfirm(t *testing.T) {
	r := newRig(t, says(`{"types":[{"id":"loafers","confidence":0.99}],"pattern":{"id":"striped","confidence":0.99}}`))
	j := r.photo("garment")
	r.run()
	if s := suggestion(t, r.until(j.ID, "done")); !s.ConfirmType || s.Type != "loafers" || s.Pattern != "" {
		t.Errorf("%+v", s)
	}
}

func TestTaggerDownKeepsJobs(t *testing.T) {
	r := newRig(t, nil)
	j := r.photo("garment")
	r.run()
	time.Sleep(200 * time.Millisecond) // several tries
	if got := r.until(j.ID, "queued"); got.Attempts != 0 {
		t.Errorf("%+v", got)
	}
	if s := r.q.Status(context.Background()); s != "degraded" {
		t.Error(s)
	}
	if e, _ := r.st.Errors(context.Background(), 10); len(e) > 1 {
		t.Errorf("%d errors stored for one outage", len(e))
	}
}

func TestTaggerComesBack(t *testing.T) {
	r := newRig(t, says(shirt))
	good := r.q.Client
	r.q.Client = Client{URL: "http://127.0.0.1:1"}
	j := r.photo("garment")
	stop := r.run()
	time.Sleep(100 * time.Millisecond)
	stop()
	r.q.Client = good
	r.run() // no Wake: it tries again by itself
	r.until(j.ID, "done")
	if s := r.q.Status(context.Background()); s != "ok" {
		t.Error(s)
	}
}

func TestThreeFailuresThenFailed(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", 500) })
	j := r.photo("garment")
	r.run()
	if got := r.until(j.ID, "failed"); got.Attempts != 3 || r.calls.Load() != 3 {
		t.Errorf("%+v after %d calls", got, r.calls.Load())
	}
	again, err := r.st.QueueTagJob(context.Background(), j.PhotoID)
	if err != nil || again.ID != j.ID || again.Attempts != 0 || again.State != "queued" {
		t.Errorf("%+v %v", again, err)
	}
	r.q.Wake()
	if r.until(j.ID, "failed"); r.calls.Load() != 6 {
		t.Errorf("%d calls", r.calls.Load())
	}
}

func TestUnreadablePhotoFailsAtOnce(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusUnprocessableEntity) })
	j := r.photo("garment")
	r.run()
	if r.until(j.ID, "failed"); r.calls.Load() != 1 {
		t.Errorf("%d calls", r.calls.Load())
	}
}

func TestOneBadPhotoDoesNotHoldUpOthers(t *testing.T) {
	first := true
	r := newRig(t, func(w http.ResponseWriter, req *http.Request) {
		if first {
			first = false
			http.Error(w, "no", 500)
			return
		}
		says(shirt)(w, req)
	})
	bad, good := r.photo("garment"), r.photo("garment")
	r.run()
	r.until(good.ID, "done")
	if j := r.until(bad.ID, "done"); j.Attempts != 1 {
		t.Errorf("%+v", j)
	}
}

func TestRestartMidJob(t *testing.T) {
	block := make(chan struct{})
	r := newRig(t, func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		select {
		case <-block:
			_, _ = io.WriteString(w, shirt)
		case <-req.Context().Done():
		}
	})
	j := r.photo("garment")
	stop := r.run()
	r.until(j.ID, "running")
	stop() // must not wait for the tagger
	close(block)
	r.run()
	if got := r.until(j.ID, "done"); got.Attempts != 0 {
		t.Errorf("a restart used an attempt: %+v", got)
	}
}

func TestPhotoDeletedWhileQueued(t *testing.T) {
	r := newRig(t, says(shirt))
	gone, kept := r.photo("garment"), r.photo("garment")
	if _, err := r.st.DeleteWaitingPhoto(context.Background(), gone.PhotoID); err != nil {
		t.Fatal(err)
	}
	r.run()
	r.until(kept.ID, "done")
	if _, err := r.st.TagJob(context.Background(), gone.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%v", err)
	}
	if e, _ := r.st.Errors(context.Background(), 10); len(e) != 0 {
		t.Errorf("%+v", e)
	}
}

func TestOldJobsRemoved(t *testing.T) {
	r := newRig(t, says(shirt))
	done, ctx := r.photo("garment"), context.Background()
	stop := r.run()
	r.until(done.ID, "done")
	stop()
	waits := r.photo("garment")
	if err := r.st.DeleteTagJobs(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.TagJob(ctx, done.ID); err != nil {
		t.Errorf("a fresh one was removed: %v", err)
	}
	if err := r.st.DeleteTagJobs(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.TagJob(ctx, done.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%v", err)
	}
	n, err := r.st.CountTagJobs(ctx)
	if err != nil || n["queued"] != 1 || len(n) != 4 {
		t.Errorf("%v %v, job %d", n, err, waits.ID)
	}
}

func TestResultHasNoUnknownTypes(t *testing.T) {
	r := newRig(t, says(`{"types":[{"id":"spacesuit","confidence":0.99}],"pattern":{"id":"wavy","confidence":0.99}}`))
	j := r.photo("garment")
	r.run()
	s := suggestion(t, r.until(j.ID, "done"))
	if s.Type != "" || s.Pattern != "" || len(s.Types) != 0 {
		t.Errorf("%+v", s)
	}
}

// item makes one of a waiting photo, and asks for its cut-out.
func (r *rig) item(photo int64) domain.Item {
	r.Helper()
	ctx := context.Background()
	i, err := r.st.CreateItem(ctx, domain.Item{Type: "coat", Colours: []string{"navy"}}.Fill())
	if err == nil {
		_, err = r.st.GivePhoto(ctx, photo, i.ID)
	}
	if err == nil {
		err = r.st.QueueCutouts(ctx)
	}
	if err != nil {
		r.Fatal(err)
	}
	return i
}

func (r *rig) quiet() {
	r.Helper()
	for range 300 {
		n, _ := r.st.CountTagJobs(context.Background())
		if n["queued"]+n["running"] == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Fatal("still busy")
}

func TestCutout(t *testing.T) {
	var asked []string
	r := newRig(t, func(w http.ResponseWriter, req *http.Request) {
		asked = append(asked, req.URL.Path)
		if req.URL.Path == "/cutout" {
			says("RIFFwebp")(w, req)
			return
		}
		says(shirt)(w, req)
	})
	i := r.item(r.photo("garment").PhotoID)
	stop := r.run()
	r.quiet()
	stop()
	if len(asked) != 2 || asked[0] != "/tag" || asked[1] != "/cutout" {
		t.Errorf("%v", asked)
	}
	i, _ = r.st.Item(context.Background(), i.ID)
	if i.CutoutID == nil {
		t.Fatal("no cut-out")
	}
	p, _ := r.st.Photo(context.Background(), *i.CutoutID)
	f, err := r.files.Open(p.File)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if b, _ := io.ReadAll(f); string(b) != "RIFFwebp" || p.Bytes != 8 || filepath.Ext(p.File) != ".webp" {
		t.Errorf("%q %+v", b, p)
	}
}

func TestCutoutThatIsNoGood(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/cutout" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		says(shirt)(w, req)
	})
	i := r.item(r.photo("garment").PhotoID)
	r.run()
	r.quiet()
	if i, _ = r.st.Item(context.Background(), i.ID); i.CutoutID != nil {
		t.Error("kept it")
	}
	if n, _ := r.st.CountTagJobs(context.Background()); n["done"] != 2 {
		t.Errorf("%v", n)
	}
}

func TestPhotoReplacedDuringItsCutout(t *testing.T) {
	var r *rig
	var i domain.Item
	r = newRig(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/cutout" {
			if _, _, err := r.st.AddPhoto(context.Background(), store.Photo{ItemID: i.ID, Kind: "garment", File: "new.jpg"}); err != nil {
				t.Error(err)
			}
		}
		says(shirt)(w, req)
	})
	i = r.item(r.photo("garment").PhotoID)
	r.run()
	r.quiet()
	r.until(r.photoAndWake(), "done") // one at a time, so the first is over now
	if got, _ := r.st.Item(context.Background(), i.ID); got.CutoutID != nil {
		t.Error("the new photo has the cut-out of the old one")
	}
	if all, _ := r.files.Before(time.Now().Add(time.Hour)); len(all) != 2 { // the photos this test made
		t.Errorf("%v", all)
	}
	if e, _ := r.st.Errors(context.Background(), 10); len(e) != 0 {
		t.Errorf("%+v", e)
	}
}

func TestPhotosFromBeforeGetCutouts(t *testing.T) {
	r := newRig(t, says("RIFFwebp"))
	i := r.item(r.photo("garment").PhotoID)
	if err := r.st.DeleteTagJobs(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	r.run()
	r.quiet()
	if i, _ = r.st.Item(context.Background(), i.ID); i.CutoutID == nil {
		t.Error("no cut-out")
	}
}

func (r *rig) photoAndWake() int64 {
	r.Helper()
	j := r.photo("garment")
	r.q.Wake()
	return j.ID
}

// The app stopped after storing a cut-out, but before noting that it was done.
func TestCutoutDoneAgainKeepsItsFile(t *testing.T) {
	r := newRig(t, says("RIFFwebp"))
	ctx := context.Background()
	i := r.item(r.photo("garment").PhotoID)
	stop := r.run()
	r.quiet()
	stop()
	for id := int64(1); id < 5; id++ {
		if j, err := r.st.TagJob(ctx, id); err == nil && j.Kind == "cutout" {
			j.State = "running"
			if err := r.st.EndTagJob(ctx, j); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.run()
	r.quiet()
	i, _ = r.st.Item(ctx, i.ID)
	p, err := r.st.Photo(ctx, *i.CutoutID)
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.files.Open(p.File)
	if err != nil {
		t.Fatalf("the item points to a picture that is gone: %v", err)
	}
	f.Close()
	if all, _ := r.files.Before(time.Now().Add(time.Hour)); len(all) != 2 {
		t.Errorf("%v", all)
	}
}
