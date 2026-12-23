package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/store"
)

// today is the date where the wardrobe is, not in UTC.
func (s *server) today() string { return s.Now().In(s.Cfg.Location).Format(time.DateOnly) }

func (s *server) listWears(w http.ResponseWriter, r *http.Request) {
	item := int64(0)
	if v := r.URL.Query().Get("item"); v != "" {
		var err error
		if item, err = strconv.ParseInt(v, 10, 64); err != nil || item < 1 {
			s.writeError(w, r, http.StatusBadRequest, "invalid", "That is not an item.")
			return
		}
	}
	ws, err := s.Store.Wears(r.Context(), item, 366)
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"wears": ws, "today": s.today()})
}

func (s *server) addWear(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OutfitID int64   `json:"outfit_id"`
		ItemIDs  []int64 `json:"item_ids"`
		Source   string  `json:"source"`
		Date     string  `json:"date"`
	}
	if !s.readJSON(w, r, &in) {
		return
	}
	if (in.OutfitID != 0) == (len(in.ItemIDs) > 0) {
		s.writeError(w, r, http.StatusBadRequest, "invalid", "Name an outfit or its pieces, not both.")
		return
	}
	today := s.today()
	if in.Date == "" {
		in.Date = today
	}
	if _, err := time.Parse(time.DateOnly, in.Date); err != nil || in.Date > today {
		s.invalid(w, r, map[string]string{"date": "Choose today or an earlier day."})
		return
	}

	var wear store.Wear
	var created bool
	var err error
	if in.OutfitID != 0 {
		var o domain.Outfit
		if o, err = s.Store.Outfit(r.Context(), in.OutfitID); err == nil {
			in.Source = o.Source
			wear, created, err = s.Store.AddWear(r.Context(), o.ID, in.Date)
		}
	} else {
		if !s.knownSource(w, r, in.Source) {
			return
		}
		ps, ok := s.pieces(w, r, plain(in.ItemIDs), neverRetired)
		if !ok {
			return
		}
		wear, created, err = s.Store.WearPieces(r.Context(), domain.Outfit{Name: nameOf(ps), Source: in.Source, Pieces: ps}, in.Date)
	}
	if err != nil {
		s.storeFailed(w, r, err, "outfit")
		return
	}
	if created {
		s.Metrics.Worn.WithLabelValues(in.Source).Inc()
	}
	s.writeJSON(w, madeOrFound(created), wear)
}
