package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/store"
)

func (s *server) itemRoutes() {
	s.mux.HandleFunc("GET /api/v1/lists", s.lists)
	s.mux.HandleFunc("GET /api/v1/items", s.listItems)
	s.mux.HandleFunc("POST /api/v1/items", s.createItem)
	s.mux.HandleFunc("GET /api/v1/items/{id}", s.getItem)
	s.mux.HandleFunc("PATCH /api/v1/items/{id}", s.patchItem)
	s.mux.HandleFunc("DELETE /api/v1/items/{id}", s.deleteItem)
}

// itemInput is what a caller may set. A field that is left out stays as it is,
// or gets the type's usual value on a new item.
type itemInput struct {
	Name       *string   `json:"name"`
	Type       *string   `json:"type"`
	Formality  *int      `json:"formality"`
	Pattern    *string   `json:"pattern"`
	Favourite  *bool     `json:"favourite"`
	Notes      *string   `json:"notes"`
	Size       *string   `json:"size"`
	Brand      *string   `json:"brand"`
	Material   *string   `json:"material"`
	Colours    *[]string `json:"colours"`
	Seasons    *[]string `json:"seasons"`
	Occasions  *[]string `json:"occasions"`
	Retired    *bool     `json:"retired"`
	PlainPhoto *bool     `json:"plain_photo"`
	Photos     []int64   `json:"photos"` // waiting photos that become this item's
	Key        string    `json:"key"`    // the same when a form is sent again; new items only
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

func (s *server) apply(in itemInput, i domain.Item) domain.Item {
	set(&i.Name, in.Name)
	set(&i.Type, in.Type)
	set(&i.Formality, in.Formality)
	set(&i.Pattern, in.Pattern)
	set(&i.Favourite, in.Favourite)
	set(&i.Notes, in.Notes)
	set(&i.Size, in.Size)
	set(&i.Brand, in.Brand)
	set(&i.Material, in.Material)
	set(&i.PlainPhoto, in.PlainPhoto)
	set(&i.Colours, in.Colours)
	set(&i.Seasons, in.Seasons)
	set(&i.Occasions, in.Occasions)
	if in.Type != nil {
		i.Slot = "" // follows the type
	}
	if in.Retired != nil {
		switch now := s.Now(); {
		case !*in.Retired:
			i.RetiredAt = nil
		case i.RetiredAt == nil:
			i.RetiredAt = &now
		}
	}
	return i.Fill()
}

const jsonBody = 64 << 10

// readJSON fills v, or answers the caller and returns false.
func (s *server) readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, jsonBody))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		if _, more := d.Token(); !errors.Is(more, io.EOF) {
			err = errors.New("more than one value")
		}
	}
	var big *http.MaxBytesError
	switch {
	case err == nil:
		return true
	case errors.As(err, &big):
		s.writeError(w, r, http.StatusRequestEntityTooLarge, "too_large", "That is too much text.")
	default:
		s.writeError(w, r, http.StatusBadRequest, "invalid", "The request could not be read.")
	}
	return false
}

func (s *server) invalid(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	s.writeJSON(w, http.StatusBadRequest, map[string]apiError{"error": {
		Code: "invalid", Message: "Some details need another look.", RequestID: obs.RequestID(r.Context()), Fields: fields}})
}

// id reads {id}; anything that is not a number matches nothing.
func id(r *http.Request) int64 {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// storeFailed answers for an error from the store.
func (s *server) storeFailed(w http.ResponseWriter, r *http.Request, err error, what string) {
	if errors.Is(err, store.ErrNotFound) {
		s.writeError(w, r, http.StatusNotFound, "not_found", "That "+what+" is not here any more.")
		return
	}
	s.fail(w, r, "database", err)
}

func (s *server) listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	many := func(key string) []string {
		if v := q.Get(key); v != "" {
			return strings.Split(v, ",")
		}
		return nil
	}
	items, err := s.Store.Items(r.Context(), store.ItemFilter{
		Types: many("type"), Colours: many("colour"), Seasons: many("season"),
		Styles: many("style"), Slots: many("slot"), Retired: q.Get("retired") == "1",
	})
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) getItem(w http.ResponseWriter, r *http.Request) {
	i, err := s.Store.Item(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "item")
		return
	}
	s.writeJSON(w, http.StatusOK, i)
}

func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	var in itemInput
	if !s.readJSON(w, r, &in) {
		return
	}
	if len(in.Key) > 64 {
		s.writeError(w, r, http.StatusBadRequest, "invalid", "The request could not be read.")
		return
	}
	var i domain.Item
	err := store.ErrNotFound
	if in.Key != "" {
		i, err = s.Store.ItemOfForm(r.Context(), in.Key)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, "database", err)
		return
	}
	i = s.apply(in, i)
	if !s.valid(w, r, i, in) {
		return
	}
	if i.ID != 0 { // the answer to the first sending was lost
		i, err = s.Store.UpdateItem(r.Context(), i)
	} else {
		i, err = s.Store.CreateItemOnce(r.Context(), i, in.Key)
	}
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	if i, ok := s.withPhotos(w, r, i, in); ok {
		s.writeJSON(w, http.StatusCreated, i)
	}
}

// valid answers the caller when it is not.
func (s *server) valid(w http.ResponseWriter, r *http.Request, i domain.Item, in itemInput) bool {
	bad := i.Validate()
	say, err := s.photosProblem(r.Context(), in.Photos, i.ID)
	if err != nil {
		s.fail(w, r, "database", err)
		return false
	}
	if say != "" {
		bad["photos"] = say
	}
	if len(bad) > 0 {
		s.invalid(w, r, bad)
	}
	return len(bad) == 0
}

// withPhotos gives the saved item its photos and reads it again.
func (s *server) withPhotos(w http.ResponseWriter, r *http.Request, i domain.Item, in itemInput) (domain.Item, bool) {
	if len(in.Photos) == 0 {
		return i, true
	}
	err := s.givePhotos(r.Context(), in.Photos, i.ID)
	s.queueCutouts(r.Context())
	if err == nil {
		i, err = s.Store.Item(r.Context(), i.ID)
	}
	if err != nil {
		s.storeFailed(w, r, err, "photo")
		return i, false
	}
	return i, true
}

func (s *server) patchItem(w http.ResponseWriter, r *http.Request) {
	var in itemInput
	if !s.readJSON(w, r, &in) {
		return
	}
	i, err := s.Store.Item(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "item")
		return
	}
	i = s.apply(in, i)
	if !s.valid(w, r, i, in) {
		return
	}
	if i, err = s.Store.UpdateItem(r.Context(), i); err != nil {
		s.storeFailed(w, r, err, "item")
		return
	}
	if i, ok := s.withPhotos(w, r, i, in); ok {
		s.writeJSON(w, http.StatusOK, i)
	}
}

func (s *server) deleteItem(w http.ResponseWriter, r *http.Request) {
	files, err := s.Store.PhotoFiles(r.Context(), id(r))
	if err == nil {
		err = s.Store.DeleteItem(r.Context(), id(r))
	}
	if err != nil {
		s.storeFailed(w, r, err, "item")
		return
	}
	s.removePhotos(r.Context(), files...)
	w.WriteHeader(http.StatusNoContent)
}
