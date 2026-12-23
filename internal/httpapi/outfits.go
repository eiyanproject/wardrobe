package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/outfit"
)

func (s *server) outfitRoutes() {
	s.mux.HandleFunc("GET /api/v1/outfits", s.listOutfits)
	s.mux.HandleFunc("POST /api/v1/outfits", s.saveOutfit)
	s.mux.HandleFunc("GET /api/v1/outfits/{id}", s.getOutfit)
	s.mux.HandleFunc("PATCH /api/v1/outfits/{id}", s.patchOutfit)
	s.mux.HandleFunc("DELETE /api/v1/outfits/{id}", s.deleteOutfit)
	s.mux.HandleFunc("POST /api/v1/outfits/check", s.checkOutfit)
	s.mux.HandleFunc("GET /api/v1/wears", s.listWears)
	s.mux.HandleFunc("POST /api/v1/wears", s.addWear)
	s.mux.HandleFunc("GET /api/v1/suggestions", s.suggestions)
	s.mux.HandleFunc("GET /api/v1/debug/suggestions", s.debugSuggestions)
}

type pieceInput struct {
	ItemID int64    `json:"item_id"`
	X      *float64 `json:"x"`
	Y      *float64 `json:"y"`
	Scale  *float64 `json:"scale"`
	Layer  *int     `json:"layer"`
}

func within[T int | float64](v *T, low, high T) *T {
	if v == nil {
		return nil
	}
	n := min(high, max(low, *v))
	return &n
}

// pieces turns what a caller sent into an outfit's pieces, or answers and
// returns false. mayRetire says which retired items are fine.
func (s *server) pieces(w http.ResponseWriter, r *http.Request, in []pieceInput, mayRetire func(int64) bool) ([]domain.Piece, bool) {
	refuse := func(say string) ([]domain.Piece, bool) {
		s.writeError(w, r, http.StatusBadRequest, "invalid", say)
		return nil, false
	}
	if len(in) == 0 {
		return refuse("An outfit needs at least one piece.")
	}
	if len(in) > len(domain.Slots) {
		return refuse("An outfit has at most one piece of each kind.")
	}
	ids := make([]int64, len(in))
	for n, p := range in {
		ids[n] = p.ItemID
	}
	items, err := s.Store.ItemsByID(r.Context(), ids)
	if err != nil {
		s.fail(w, r, "database", err)
		return nil, false
	}
	out := []domain.Piece{}
	for _, p := range in {
		i, ok := items[p.ItemID]
		switch {
		case !ok:
			return refuse("One of these pieces is not in the wardrobe any more.")
		case i.RetiredAt != nil && !mayRetire(i.ID):
			return refuse(i.Name + " is retired. Bring it back to use it.")
		case slices.ContainsFunc(out, func(o domain.Piece) bool { return o.Slot == i.Slot }):
			return refuse("An outfit has at most one piece of each kind.")
		}
		out = append(out, domain.Piece{
			ItemID: i.ID, Slot: i.Slot, Item: &i,
			X: within(p.X, 0, 1), Y: within(p.Y, 0, 1), Scale: within(p.Scale, 0.25, 3), Layer: within(p.Layer, 0, 20),
		})
	}
	domain.SortPieces(out)
	return out, true
}

func neverRetired(int64) bool { return false }

func plain(ids []int64) []pieceInput {
	out := make([]pieceInput, len(ids))
	for n, id := range ids {
		out[n].ItemID = id
	}
	return out
}

// nameOf is for an outfit nobody named: its first two pieces.
func nameOf(ps []domain.Piece) string {
	names := []string{}
	for _, p := range ps[:min(2, len(ps))] {
		names = append(names, p.Item.Name)
	}
	name := []rune(strings.Join(names, ", "))
	return string(name[:min(80, len(name))])
}

// outfitName tidies a name, or answers and returns false.
func (s *server) outfitName(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 80 {
		s.invalid(w, r, map[string]string{"name": "Use at most 80 characters."})
		return "", false
	}
	return name, true
}

func (s *server) knownSource(w http.ResponseWriter, r *http.Request, source string) bool {
	if slices.Contains(domain.Sources, source) {
		return true
	}
	s.invalid(w, r, map[string]string{"source": "Choose suggested or picked."})
	return false
}

func (s *server) listOutfits(w http.ResponseWriter, r *http.Request) {
	os, err := s.Store.Outfits(r.Context())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"outfits": os, "today": s.today()})
}

func (s *server) getOutfit(w http.ResponseWriter, r *http.Request) {
	o, err := s.Store.Outfit(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	s.writeJSON(w, http.StatusOK, o)
}

func (s *server) saveOutfit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string       `json:"name"`
		Source string       `json:"source"`
		Pieces []pieceInput `json:"pieces"`
	}
	if !s.readJSON(w, r, &in) || !s.knownSource(w, r, in.Source) {
		return
	}
	name, ok := s.outfitName(w, r, in.Name)
	if !ok {
		return
	}
	ps, ok := s.pieces(w, r, in.Pieces, neverRetired)
	if !ok {
		return
	}
	o, created, err := s.Store.SaveOutfit(r.Context(), domain.Outfit{Name: name, Source: in.Source, Pieces: ps}, nameOf(ps))
	if err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	s.writeJSON(w, madeOrFound(created), o)
}

func madeOrFound(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

func (s *server) patchOutfit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   *string       `json:"name"`
		Pieces *[]pieceInput `json:"pieces"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	o, err := s.Store.Outfit(r.Context(), id(r))
	if err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	var ps []domain.Piece
	if in.Pieces != nil {
		had := func(id int64) bool {
			return slices.ContainsFunc(o.Pieces, func(p domain.Piece) bool { return p.ItemID == id })
		}
		var ok bool
		if ps, ok = s.pieces(w, r, *in.Pieces, had); !ok {
			return
		}
	}
	if in.Name != nil {
		name, ok := s.outfitName(w, r, *in.Name)
		if !ok {
			return
		}
		if name == "" {
			name = nameOf(o.Pieces)
			if ps != nil {
				name = nameOf(ps)
			}
		}
		in.Name = &name
	}
	if o, err = s.Store.UpdateOutfit(r.Context(), o.ID, in.Name, ps); err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	s.writeJSON(w, http.StatusOK, o)
}

func (s *server) deleteOutfit(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteOutfit(r.Context(), id(r)); err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkOutfit judges pieces someone put together. It stores nothing.
func (s *server) checkOutfit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemIDs  []int64 `json:"item_ids"`
		Occasion string  `json:"occasion"`
		Style    string  `json:"style"`
		Time     string  `json:"time"`
		Season   string  `json:"season"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	q, ok := s.moment(w, r, outfit.Request{Occasion: in.Occasion, Style: in.Style, Time: in.Time, Season: in.Season})
	if !ok {
		return
	}
	ps, ok := s.pieces(w, r, plain(in.ItemIDs), func(int64) bool { return true })
	if !ok {
		return
	}
	worn, err := s.Store.LastWorn(r.Context(), s.today())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	items := make([]domain.Item, len(ps))
	for n, p := range ps {
		items[n] = *p.Item
	}
	s.writeJSON(w, http.StatusOK, outfit.Score(items, worn, q))
}
