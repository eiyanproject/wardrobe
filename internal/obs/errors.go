package obs

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/eiyanproject/wardrobe/internal/store"
)

type ErrorStore interface {
	AddError(context.Context, store.ErrorRow) error
}

// Kinds are the values of wardrobe_errors_total{kind}.
var Kinds = []string{"panic", "http", "database", "photo", "tagger", "job", "browser"}

// Report is an error that brings its own stack and place, such as one from
// the browser.
type Report struct{ Message, Stack, Route string }

func (r Report) Error() string { return r.Message }

// Recorder keeps an error in the database, counts it and sends it to
// GlitchTip. It never fails or slows the request that had the error.
type Recorder struct {
	store   ErrorStore
	client  *sentry.Client // nil: no DSN
	version string
	metrics *Metrics
}

func NewRecorder(st ErrorStore, dsn, version string, m *Metrics) (*Recorder, error) {
	r := &Recorder{store: st, version: version, metrics: m}
	if dsn == "" {
		return r, nil
	}
	c, err := sentry.NewClient(sentry.ClientOptions{
		Dsn: dsn, Release: version, ServerName: "wardrobe", Environment: "production",
		AttachStacktrace: false,
	})
	if err != nil {
		return nil, fmt.Errorf("SENTRY_DSN: %w", err)
	}
	r.client = c
	return r, nil
}

func (r *Recorder) Capture(ctx context.Context, kind string, err error) {
	if !slices.Contains(Kinds, kind) {
		kind = "http"
	}
	row := store.ErrorRow{
		At: time.Now(), Kind: kind, Message: clip(err.Error(), 2000), Version: r.version,
		Route: RouteOf(ctx), RequestID: RequestID(ctx),
	}
	if rep, ok := err.(Report); ok {
		row.Stack = clip(rep.Stack, 8000)
		row.Route = rep.Route
	} else {
		row.Stack = clip(string(debug.Stack()), 8000)
	}
	r.metrics.Errors.WithLabelValues(kind).Inc()

	// The request may already be cancelled; the error is kept all the same.
	keep, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = r.store.AddError(keep, row) // nowhere left to report this one

	if r.client == nil {
		return
	}
	e := sentry.NewEvent()
	e.Level = sentry.LevelError
	e.Transaction = row.Route
	e.Exception = []sentry.Exception{{Type: kind, Value: row.Message}}
	// Group by what and where, so one bug is one issue.
	e.Fingerprint = []string{kind, row.Route, fmt.Sprintf("%T", err), firstLine(row.Message)}
	e.Tags = map[string]string{"kind": kind, "route": row.Route, "request_id": row.RequestID}
	e.Contexts = map[string]sentry.Context{"details": {"stack": row.Stack}}
	r.client.CaptureEvent(e, nil, nil)
}

// Flush waits for what is still being sent.
func (r *Recorder) Flush(d time.Duration) {
	if r.client != nil {
		r.client.Flush(d)
	}
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	return s
}
