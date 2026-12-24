// Package tagqueue has the photos looked at by the tagger, one at a time and
// in the background, and turns its answers into suggestions.
package tagqueue

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/eiyanproject/wardrobe/internal/colour"
	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
)

// Suggestion is what the person is offered. A field that is empty was not
// clear enough to suggest; Types are the closest three all the same.
type Suggestion struct {
	Type        string         `json:"type"`
	Types       []domain.Guess `json:"types"`
	ConfirmType bool           `json:"confirm_type"`
	Pattern     string         `json:"pattern"`
	Colours     []colour.Share `json:"colours"`
	Seasons     []string       `json:"seasons"`
	Formality   int            `json:"formality"`
	Text        string         `json:"text"`
	Size        string         `json:"size"`
	Material    string         `json:"material"`
}

// Measured on 111 labelled photos; see the Sizing note. From typeSure on, 95%
// of the types shown were right. Patterns on shoes were mostly wrong.
const (
	typeSure    = 0.55
	patternSure = 0.85
	tries       = 3
)

func suggest(t domain.Tags, colours []colour.Share) Suggestion {
	s := Suggestion{Types: []domain.Guess{}, Colours: colours, Seasons: []string{}, Text: t.Text, Size: t.Size, Material: t.Material}
	if s.Colours == nil {
		s.Colours = []colour.Share{}
	}
	for _, g := range t.Types {
		if _, ok := domain.TypeByID(g.ID); ok {
			s.Types = append(s.Types, g)
		}
	}
	if len(s.Types) == 0 {
		return s
	}
	best, _ := domain.TypeByID(s.Types[0].ID)
	s.ConfirmType = best.Slot == "shoes"
	if s.Types[0].Confidence >= typeSure {
		s.Type, s.Formality, s.Seasons = best.ID, best.Formality, best.Seasons
	}
	if t.Pattern.Confidence >= patternSure && best.Slot != "shoes" && slices.Contains(domain.Patterns, t.Pattern.ID) {
		s.Pattern = t.Pattern.ID
	}
	return s
}

type Queue struct {
	Client    Client
	DownWait  time.Duration // until a tagger that is down is tried again
	RetryWait time.Duration // after a failure

	store   *store.Store
	files   photo.Files
	errors  *obs.Recorder
	metrics *obs.Metrics
	log     *slog.Logger
	wake    chan struct{}

	mu      sync.Mutex // for the last health check
	healthy bool
	checked time.Time
}

func New(st *store.Store, files photo.Files, c Client, rec *obs.Recorder, m *obs.Metrics, log *slog.Logger) *Queue {
	return &Queue{Client: c, DownWait: 30 * time.Second, RetryWait: 5 * time.Second,
		store: st, files: files, errors: rec, metrics: m, log: log, wake: make(chan struct{}, 1)}
}

// Wake says that there may be work. It never waits.
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Status is "ok" or "degraded", asked of the tagger at most every 5 seconds.
func (q *Queue) Status(ctx context.Context) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if time.Since(q.checked) > 5*time.Second {
		q.healthy, q.checked = q.Client.Healthy(ctx), time.Now()
	}
	if q.healthy {
		return "ok"
	}
	return "degraded"
}

// Run works until ctx ends. A job it is busy with then is done again later.
func (q *Queue) Run(ctx context.Context) {
	// Cut-outs also for photos from before there were any.
	if err := errors.Join(q.store.RequeueTagJobs(ctx), q.store.QueueCutouts(ctx)); err != nil {
		q.failed(ctx, "database", err)
	}
	down := false
	for ctx.Err() == nil {
		err := q.next(ctx)
		if errors.Is(err, ErrDown) != down {
			if down = !down; down {
				q.log.Warn("the tagger is down; photos wait")
			} else {
				q.log.Info("the tagger answers again")
			}
		}
		var wait <-chan time.Time
		switch {
		case err == nil:
			continue
		case errors.Is(err, store.ErrNotFound): // nothing to do
		case down:
			wait = time.After(q.DownWait)
		default:
			wait = time.After(q.RetryWait)
		}
		wake := q.wake
		if wait != nil {
			wake = nil // new photos do not make a broken tagger better
		}
		select {
		case <-ctx.Done():
		case <-wait:
		case <-wake:
		}
	}
}

// next does one job. The error says why to wait before another.
func (q *Queue) next(ctx context.Context) error {
	j, err := q.store.NextTagJob(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err != nil {
		q.failed(ctx, "database", err)
		return err
	}
	start := time.Now()
	result, err := q.do(ctx, j)
	if ctx.Err() != nil {
		return nil // stays "running": Run puts it back at the next start
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil // the photo was deleted, and this job with it
	}
	j.State, j.Error = "done", ""
	switch {
	case err == nil:
		j.Result, err = json.Marshal(result)
		if err != nil {
			return err
		}
		if j.Kind == "tag" {
			q.metrics.Tagged.Observe(time.Since(start).Seconds())
		}
	case errors.Is(err, ErrDown):
		j.State = "queued"
	default:
		j.Attempts++
		j.State, j.Error = "queued", err.Error()
		if j.Attempts >= tries || errors.Is(err, ErrUnreadable) {
			j.State = "failed"
			q.failed(ctx, "tagger", err)
		}
	}
	if e := q.store.EndTagJob(ctx, j); e != nil {
		q.failed(ctx, "database", e)
		return e
	}
	q.log.Info("tag job", "id", j.ID, "kind", j.Kind, "state", j.State, "attempts", j.Attempts, "ms", time.Since(start).Milliseconds())
	if errors.Is(err, ErrUnreadable) {
		return nil // the photo's fault, so the next one need not wait
	}
	return err
}

// do gives what is worth keeping as the job's result.
func (q *Queue) do(ctx context.Context, j store.TagJob) (any, error) {
	p, err := q.store.Photo(ctx, j.PhotoID)
	if err != nil {
		return nil, err
	}
	f, err := q.files.Open(p.File)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if j.Kind == "cutout" {
		return q.cutOut(ctx, p, b)
	}
	tags, err := q.Client.Tag(ctx, p.Kind, b)
	if err != nil || p.Kind != "garment" {
		return suggest(tags, nil), err
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return suggest(tags, colour.Main(img)), nil
}

func (q *Queue) cutOut(ctx context.Context, p store.Photo, photo []byte) (any, error) {
	picture, err := q.Client.Cutout(ctx, photo)
	if err != nil || len(picture) == 0 {
		return map[string]bool{"used": false}, err
	}
	var r [12]byte // a new name each time: the one before may still be in use
	_, _ = rand.Read(r[:])
	name := hex.EncodeToString(r[:]) + ".webp"
	if err := q.files.Save(name, picture); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(picture)
	replaced, err := q.store.AddCutout(ctx, p.ID, store.Photo{File: name, Bytes: int64(len(picture)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		return nil, errors.Join(err, q.files.Remove(name)) // the photo may have been replaced meanwhile
	}
	for _, old := range replaced {
		if err := q.files.Remove(old); err != nil {
			q.failed(ctx, "photo", err) // the clean-up finds it
		}
	}
	return map[string]bool{"used": true}, nil
}

func (q *Queue) failed(ctx context.Context, kind string, err error) {
	if ctx.Err() == nil { // else the app is stopping
		q.errors.Capture(ctx, kind, err)
	}
}
