package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
)

func (s *server) photoRoutes() {
	s.mux.HandleFunc("POST /api/v1/items/{id}/photos", s.addItemPhoto)
	s.mux.HandleFunc("POST /api/v1/photos", func(w http.ResponseWriter, r *http.Request) { s.addPhoto(w, r, 0) })
	s.mux.HandleFunc("GET /api/v1/photos", s.waitingPhotos)
	s.mux.HandleFunc("DELETE /api/v1/photos/{id}", s.deletePhoto)
	s.mux.HandleFunc("GET /api/v1/photos/{id}", func(w http.ResponseWriter, r *http.Request) { s.sendPhoto(w, r, false) })
	s.mux.HandleFunc("GET /api/v1/photos/{id}/thumb", func(w http.ResponseWriter, r *http.Request) { s.sendPhoto(w, r, true) })
}

func thumbName(file string) string { return strings.TrimSuffix(file, ".jpg") + "_t.jpg" }

// drain takes in the rest of a reasonable upload, whatever happened: a phone
// that is still sending would otherwise see a broken connection, not the reason.
func drain(r *http.Request) { _, _ = io.CopyN(io.Discard, r.Body, 50_000_000) }

func (s *server) addItemPhoto(w http.ResponseWriter, r *http.Request) {
	defer drain(r)
	if _, err := s.Store.Item(r.Context(), id(r)); err != nil {
		s.storeFailed(w, r, err, "item")
		return
	}
	s.addPhoto(w, r, id(r))
}

// addPhoto stores a photo for item, or one that waits for its item when that
// is 0, and has it looked at.
func (s *server) addPhoto(w http.ResponseWriter, r *http.Request, item int64) {
	defer drain(r)

	kind := r.URL.Query().Get("kind")
	if !slices.Contains([]string{"garment", "label"}, kind) {
		s.writeError(w, r, http.StatusBadRequest, "invalid", "Say whether the photo shows the garment or its label.")
		return
	}
	part, err := photoPart(r)
	if err != nil {
		s.writeError(w, r, http.StatusBadRequest, "invalid", "No photo was sent.")
		return
	}
	res, err := photo.Process(part)
	if err != nil {
		s.photoFailed(w, r, err)
		return
	}
	var b [12]byte
	_, _ = rand.Read(b[:])
	file := hex.EncodeToString(b[:]) + ".jpg"
	err = s.Files.Save(file, res.Photo)
	if err == nil {
		err = s.Files.Save(thumbName(file), res.Thumb)
	}
	if err != nil {
		s.removePhotos(r.Context(), file)
		s.photoFailed(w, r, err)
		return
	}
	p, replaced, err := s.Store.AddPhoto(r.Context(), store.Photo{
		ItemID: item, Kind: kind, File: file, Bytes: int64(len(res.Photo) + len(res.Thumb)), SHA256: res.SHA256})
	if err != nil {
		s.removePhotos(r.Context(), file)
		s.storeFailed(w, r, err, "item")
		return
	}
	s.removePhotos(r.Context(), replaced...)
	if item != 0 && kind == "garment" {
		s.queueCutouts(r.Context())
	}
	v := photoView{Photo: p}
	if item == 0 || kind == "label" { // the garment of a saved item has its tags
		if v.Job, err = s.queueTags(r.Context(), p.ID); err != nil {
			s.Errors.Capture(r.Context(), "database", err) // the photo itself is safe
		}
	}
	s.writeJSON(w, http.StatusCreated, v)
}

// photoPart finds the form field "photo" without putting the form in memory.
func photoPart(r *http.Request) (io.Reader, error) {
	form, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		p, err := form.NextPart()
		if err != nil {
			return nil, err
		}
		if p.FormName() == "photo" {
			return p, nil
		}
	}
}

func (s *server) photoFailed(w http.ResponseWriter, r *http.Request, err error) {
	const unsupported = http.StatusUnsupportedMediaType
	switch {
	case errors.Is(err, photo.ErrTooLarge):
		s.writeError(w, r, http.StatusRequestEntityTooLarge, "too_large", "That photo is too large. The limit is 15 MB.")
	case errors.Is(err, photo.ErrTooManyPixels):
		s.writeError(w, r, http.StatusRequestEntityTooLarge, "too_large", "That photo has too many pixels. Save a smaller copy and try again.")
	case errors.Is(err, photo.ErrType):
		s.writeError(w, r, unsupported, "unsupported_photo", "That is not a photo this app can read. Use a JPEG, PNG or WebP.")
	case errors.Is(err, photo.ErrDamaged):
		s.writeError(w, r, unsupported, "unsupported_photo", "That photo is damaged. Try another one.")
	case errors.Is(err, photo.ErrDiskFull):
		s.Errors.Capture(r.Context(), "photo", err)
		s.writeError(w, r, http.StatusInsufficientStorage, "disk_full", "There is no room for more photos. Everything else still works.")
	case errors.Is(err, io.ErrUnexpectedEOF), r.Context().Err() != nil:
		s.writeError(w, r, http.StatusBadRequest, "invalid", "The upload stopped before it was complete.")
	default:
		s.fail(w, r, "photo", err)
	}
}

// removePhotos deletes files with their thumbnails. One that cannot be deleted
// now is found by the daily clean-up.
func (s *server) removePhotos(ctx context.Context, files ...string) {
	for _, f := range files {
		if err := errors.Join(s.Files.Remove(f), s.Files.Remove(thumbName(f))); err != nil {
			s.Errors.Capture(ctx, "photo", err)
		}
	}
}

func (s *server) sendPhoto(w http.ResponseWriter, r *http.Request, thumb bool) {
	p, err := s.Store.Photo(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "photo")
		return
	}
	name, kind := p.File, "image/jpeg"
	if strings.HasSuffix(name, ".webp") { // a cut-out; it is small already and has no thumbnail
		kind = "image/webp"
	} else if thumb {
		name = thumbName(name)
	}
	f, err := s.Files.Open(name)
	if err != nil {
		s.Errors.Capture(r.Context(), "photo", err)
		s.writeError(w, r, http.StatusNotFound, "not_found", "That photo is not here any more.")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The picture behind an id never changes.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
}
