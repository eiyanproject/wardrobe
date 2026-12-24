package tagger

import (
	"bytes"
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

// body reads the photo that was sent, or answers and returns nil.
func body(rw http.ResponseWriter, r *http.Request) []byte {
	photo, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, maxPhoto))
	var big *http.MaxBytesError
	switch {
	case errors.As(err, &big):
		http.Error(rw, "over 1 MB", http.StatusRequestEntityTooLarge)
	case err != nil:
		http.Error(rw, "cut off", http.StatusBadRequest)
	case len(photo) == 0:
		http.Error(rw, "no photo", http.StatusUnprocessableEntity)
	default:
		return photo
	}
	return nil
}

// failed answers for err, if there is one.
func failed(rw http.ResponseWriter, log *slog.Logger, kind string, start time.Time, err error) bool {
	ms := time.Since(start).Milliseconds()
	switch {
	case errors.Is(err, ErrPhoto):
		log.Info("not a photo", "kind", kind, "ms", ms)
		http.Error(rw, "the photo cannot be read", http.StatusUnprocessableEntity)
	case err != nil:
		log.Error("failed", "kind", kind, "ms", ms, "err", err.Error())
		http.Error(rw, "failed", http.StatusInternalServerError)
	default:
		log.Info("done", "kind", kind, "ms", ms)
	}
	return err != nil
}

// NewServer answers the app. read turns the photo of a label into text; cutOut
// takes the background away, or gives nil when that does not work out.
func NewServer(w *Worker, read func([]byte) (string, error), cutOut func([]byte) ([]byte, error), log *slog.Logger) http.Handler {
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
		photo := body(rw, r)
		if photo == nil {
			return
		}
		start := time.Now()
		var err error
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
		if failed(rw, log, kind, start, err) {
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(tags)
	})
	mux.HandleFunc("POST /cutout", func(rw http.ResponseWriter, r *http.Request) {
		photo := body(rw, r)
		if photo == nil {
			return
		}
		start := time.Now()
		var picture []byte
		err := w.Alone(func() (err error) {
			picture, err = cutOut(photo)
			return err
		})
		if failed(rw, log, "cutout", start, err) {
			return
		}
		if picture == nil {
			rw.WriteHeader(http.StatusNoContent)
			return
		}
		rw.Header().Set("Content-Type", "image/webp")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.Copy(rw, bytes.NewReader(picture))
	})
	return mux
}
