// Package obs is what the app says about itself: logs, metrics and errors.
package obs

import (
	"io"
	"log/slog"
	"strings"
)

// NewLogger writes one JSON object per line with the keys of the homelab
// service contract: ts, level, msg, svc.
func NewLogger(w io.Writer) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) > 0 {
				return a
			}
			switch a.Key {
			case slog.TimeKey:
				a.Key = "ts"
			case slog.LevelKey:
				a.Value = slog.StringValue(strings.ToLower(a.Value.String()))
			}
			return a
		},
	})
	return slog.New(h).With("svc", "wardrobe")
}
