package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/eiyanproject/wardrobe/internal/store"
)

func (s *server) taggingRoutes() {
	s.mux.HandleFunc("POST /api/v1/photos/{id}/tag", s.tagPhoto)
	s.mux.HandleFunc("GET /api/v1/tag-jobs/{id}", s.tagJob)
}

// jobView is a job and whether anybody is there to do it.
type jobView struct {
	store.TagJob
	Tagger string `json:"tagger"`
}

// photoView is a photo with its job, if there is one.
type photoView struct {
	store.Photo
	Job *jobView `json:"job"`
}

func (s *server) taggerStatus(ctx context.Context) string {
	if s.Tags == nil {
		return "not_set_up"
	}
	return s.Tags.Status(ctx)
}

func (s *server) queueTags(ctx context.Context, photo int64) (*jobView, error) {
	if s.Tags == nil {
		return nil, nil
	}
	j, err := s.Store.QueueTagJob(ctx, photo)
	if err != nil {
		return nil, err
	}
	s.Tags.Wake()
	return &jobView{j, s.taggerStatus(ctx)}, nil
}

// queueCutouts is for after an item got a photo. If it fails, the next start of
// the app asks again.
func (s *server) queueCutouts(ctx context.Context) {
	if s.Tags == nil {
		return
	}
	if err := s.Store.QueueCutouts(ctx); err != nil {
		s.Errors.Capture(ctx, "database", err)
		return
	}
	s.Tags.Wake()
}

// tagPhoto is also "Try again".
func (s *server) tagPhoto(w http.ResponseWriter, r *http.Request) {
	j, err := s.queueTags(r.Context(), id(r))
	switch {
	case err != nil:
		s.storeFailed(w, r, err, "photo")
	case j == nil:
		s.writeError(w, r, http.StatusServiceUnavailable, "no_tagger", "Automatic tags are not set up.")
	default:
		s.writeJSON(w, http.StatusAccepted, j)
	}
}

func (s *server) tagJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.Store.TagJob(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "photo")
		return
	}
	s.writeJSON(w, http.StatusOK, jobView{j, s.taggerStatus(r.Context())})
}

// waitingPhotos are those whose item was never saved, for coming back to it.
func (s *server) waitingPhotos(w http.ResponseWriter, r *http.Request) {
	photos, err := s.Store.WaitingPhotos(r.Context())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	out := []photoView{}
	for _, p := range photos {
		v := photoView{Photo: p}
		j, err := s.Store.TagJobOf(r.Context(), p.ID)
		if err == nil {
			v.Job = &jobView{j, s.taggerStatus(r.Context())}
		} else if !errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, "database", err)
			return
		}
		out = append(out, v)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"photos": out})
}

func (s *server) deletePhoto(w http.ResponseWriter, r *http.Request) {
	file, err := s.Store.DeleteWaitingPhoto(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "photo")
		return
	}
	s.removePhotos(r.Context(), file)
	w.WriteHeader(http.StatusNoContent)
}

// photosProblem is what keeps photos from being given to item (0: a new one).
func (s *server) photosProblem(ctx context.Context, photos []int64, item int64) (string, error) {
	kinds := map[string]bool{}
	for _, n := range photos {
		p, err := s.Store.Photo(ctx, n)
		if errors.Is(err, store.ErrNotFound) || err == nil && p.ItemID != 0 && p.ItemID != item {
			return "That photo is not here any more. Add it again.", nil
		}
		if err != nil {
			return "", err
		}
		if kinds[p.Kind] {
			return "Choose one photo of each kind.", nil
		}
		kinds[p.Kind] = true
	}
	return "", nil
}

func (s *server) givePhotos(ctx context.Context, photos []int64, item int64) error {
	for _, n := range photos {
		replaced, err := s.Store.GivePhoto(ctx, n, item)
		if err != nil {
			return err
		}
		s.removePhotos(ctx, replaced...)
	}
	return nil
}
