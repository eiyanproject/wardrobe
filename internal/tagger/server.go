package tagger

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// maxPhoto is over what the app stores (500 KB), with room to spare.
const maxPhoto = 1_000_000

// NewServer answers the app. read turns the photo of a label into text.
func NewServer(w *Worker, read func([]byte) (string, error), log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(rw, `{"status":"ok"}`)
	})
	mux.HandleFunc("POST /tag", func(rw http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		if kind != "garment" && kind != "label" {
			http.Error(rw, "kind is garment or label", http.StatusBadRequest)
			return
		}
		photo, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, maxPhoto))
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			http.Error(rw, "over 1 MB", http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			http.Error(rw, "cut off", http.StatusBadRequest)
			return
		}
		if len(photo) == 0 {
			http.Error(rw, "no photo", http.StatusUnprocessableEntity)
			return
		}

		start := time.Now()
		var tags domain.Tags
		if kind == "garment" {
			tags, err = w.Tag(photo)
		} else {
			err = w.Alone(func() error {
				text, err := read(photo)
				if err != nil {
					return err
				}
				tags.Text = text
				tags.Size, tags.Material = readLabel(text)
				return nil
			})
		}
		ms := time.Since(start).Milliseconds()
		if errors.Is(err, ErrPhoto) {
			log.Info("not a photo", "kind", kind, "ms", ms)
			http.Error(rw, "the photo cannot be read", http.StatusUnprocessableEntity)
			return
		}
		if err != nil {
			log.Error("tagging failed", "kind", kind, "ms", ms, "err", err.Error())
			http.Error(rw, "tagging failed", http.StatusInternalServerError)
			return
		}
		log.Info("tagged", "kind", kind, "ms", ms)
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(tags)
	})
	return mux
}
