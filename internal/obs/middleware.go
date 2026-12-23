package obs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type ctxKey int

const requestKey ctxKey = 0

// request travels in the context. The router fills in r.Pattern later, so the
// route is read from r when it is needed.
type request struct {
	id string
	r  *http.Request
}

// RequestID is the id shown to the person, in the log and in GlitchTip.
func RequestID(ctx context.Context) string {
	if q, ok := ctx.Value(requestKey).(*request); ok {
		return q.id
	}
	return ""
}

// RouteOf is the route template of the request ctx belongs to, or "".
func RouteOf(ctx context.Context) string {
	if q, ok := ctx.Value(requestKey).(*request); ok {
		return Route(q.r)
	}
	return ""
}

// Route is the template a request matched, never the path itself: every new
// label value is a stored time series.
func Route(r *http.Request) string {
	if r.Pattern == "" {
		return "unmatched"
	}
	if _, path, ok := strings.Cut(r.Pattern, " "); ok {
		return path
	}
	return r.Pattern
}

func method(m string) string {
	switch m {
	case "GET", "HEAD", "POST", "PATCH", "PUT", "DELETE", "OPTIONS":
		return m
	}
	return "other"
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Observe gives every request an id, a log line and its metrics. onPanic
// answers a request whose handler panicked.
func Observe(next http.Handler, m *Metrics, log *slog.Logger, onPanic func(w http.ResponseWriter, r *http.Request, p any, started bool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var b [8]byte
		_, _ = rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		w.Header().Set("X-Request-ID", id)
		q := &request{id: id}
		r = r.WithContext(context.WithValue(r.Context(), requestKey, q))
		q.r = r
		sw := &statusWriter{ResponseWriter: w}

		func() {
			defer func() {
				if p := recover(); p != nil {
					onPanic(sw, r, p, sw.status != 0)
				}
			}()
			next.ServeHTTP(sw, r)
		}()

		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		took := time.Since(start)
		route := Route(r)
		m.Requests.WithLabelValues(route, method(r.Method), strconv.Itoa(sw.status)).Inc()
		m.Duration.WithLabelValues(route).Observe(took.Seconds())
		switch route {
		case "/healthz", "/readyz", "/metrics", "/":
			if sw.status < 400 {
				return // polled every few seconds, or a static file
			}
		}
		level := slog.LevelInfo
		if sw.status >= 500 {
			level = slog.LevelError
		}
		log.Log(r.Context(), level, "request", "route", route, "method", method(r.Method),
			"status", sw.status, "dur_ms", took.Milliseconds(), "request_id", id)
	})
}
