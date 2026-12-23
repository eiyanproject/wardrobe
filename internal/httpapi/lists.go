package httpapi

import (
	"net/http"
	"strings"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

type choice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func choices(ids []string) []choice {
	out := []choice{}
	for _, id := range ids {
		label := strings.ToUpper(id[:1]) + id[1:]
		if id == "onepiece" {
			label = "One-piece"
		}
		out = append(out, choice{id, label})
	}
	return out
}

// lists gives the pages every fixed list, so they need no copy of their own.
func (s *server) lists(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{
		"types":     domain.Types,
		"colours":   domain.Colours,
		"styles":    domain.Styles,
		"slots":     choices(domain.Slots),
		"seasons":   choices(domain.Seasons),
		"occasions": choices(domain.Occasions),
		"times":     choices(domain.Times),
		"patterns":  choices(domain.Patterns),
	})
}
