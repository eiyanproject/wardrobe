package httpapi

import (
	"net/http"
	"slices"

	"github.com/eiyanproject/wardrobe/internal/domain"
	"github.com/eiyanproject/wardrobe/internal/outfit"
	"github.com/eiyanproject/wardrobe/internal/store"
)

// moment fills in the time and season, or answers and returns false.
func (s *server) moment(w http.ResponseWriter, r *http.Request, q outfit.Request) (outfit.Request, bool) {
	q.Day = s.Now().In(s.Cfg.Location)
	tm, season := outfit.MomentAt(q.Day)
	if q.Time == "" {
		q.Time = tm
	}
	if q.Season == "" {
		q.Season = season
	}
	bad := map[string]string{}
	for _, f := range []struct {
		name, value string
		list        []string
	}{{"occasion", q.Occasion, domain.Occasions}, {"time", q.Time, domain.Times}, {"season", q.Season, domain.Seasons}} {
		if !slices.Contains(f.list, f.value) {
			bad[f.name] = "Choose from the list."
		}
	}
	if _, ok := domain.StyleByID(q.Style); !ok {
		bad["style"] = "Choose from the list."
	}
	if len(bad) > 0 {
		s.invalid(w, r, bad)
		return q, false
	}
	return q, true
}

func (s *server) explain(w http.ResponseWriter, r *http.Request) (q outfit.Request, a outfit.Answer, all []outfit.Candidate, ok bool) {
	v := r.URL.Query()
	q, ok = s.moment(w, r, outfit.Request{Occasion: v.Get("occasion"), Style: v.Get("style"), Time: v.Get("time"), Season: v.Get("season")})
	if !ok {
		return q, a, nil, false
	}
	items, err := s.Store.Items(r.Context(), store.ItemFilter{})
	if err != nil {
		s.fail(w, r, "database", err)
		return q, a, nil, false
	}
	// Before today: wearing a suggestion must not swap it for another one.
	worn, err := s.Store.LastWorn(r.Context(), s.today())
	if err != nil {
		s.fail(w, r, "database", err)
		return q, a, nil, false
	}
	a, all = outfit.Explain(items, worn, q)
	return q, a, all, true
}

func (s *server) suggestions(w http.ResponseWriter, r *http.Request) {
	q, a, _, ok := s.explain(w, r)
	if !ok {
		return
	}
	worn, err := s.Store.WornOn(r.Context(), s.today())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	saved, err := s.Store.SavedKeys(r.Context())
	if err != nil {
		s.fail(w, r, "database", err)
		return
	}
	type card struct {
		outfit.Scored
		WornToday bool `json:"worn_today"`
		Saved     bool `json:"saved"`
	}
	cards := []card{}
	for _, o := range a.Outfits {
		ids := make([]int64, len(o.Items))
		for n, i := range o.Items {
			ids[n] = i.ID
		}
		key := domain.Key(ids)
		cards = append(cards, card{o, worn[key], saved[key]})
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"asked": q, "outfits": cards, "missing": a.Missing, "why": a.Why, "style": a.Style, "fallback": a.Fallback})
}

// debugSuggestions shows why an outfit won: every one that was judged.
func (s *server) debugSuggestions(w http.ResponseWriter, r *http.Request) {
	if q, a, all, ok := s.explain(w, r); ok {
		s.writeJSON(w, http.StatusOK, map[string]any{"asked": q, "style": a.Style, "fallback": a.Fallback, "missing": a.Missing, "candidates": all})
	}
}
