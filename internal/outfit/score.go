package outfit

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// Request is the moment to dress for.
type Request struct {
	Occasion string    `json:"occasion"`
	Style    string    `json:"style"`
	Time     string    `json:"time"`
	Season   string    `json:"season"`
	Day      time.Time `json:"-"`
}

// Points add up to at most 100.
type Points struct {
	Fit    int `json:"fit"`    // 40: how close to the wanted formality
	Season int `json:"season"` // 20
	Colour int `json:"colour"` // 20
	Rest   int `json:"rest"`   // 15: not worn lately
	Extra  int `json:"extra"`  // 5: a favourite; dark in the evening
	Total  int `json:"total"`
}

type Scored struct {
	Items   []domain.Item `json:"items"`
	Points  Points        `json:"points"`
	Reasons []string      `json:"reasons"`
}

var occasionRange = map[string][2]int{
	"home": {1, 2}, "sport": {1, 2}, "travel": {1, 3}, "everyday": {1, 3},
	"date": {2, 5}, "work": {2, 5}, "party": {2, 5}, "ceremony": {4, 5},
}

// allowed is the formality to look for. When the style never fits the
// occasion, the style wins and unusual is true.
func allowed(q Request) (low, high int, unusual bool) {
	st, _ := domain.StyleByID(q.Style)
	o, known := occasionRange[q.Occasion]
	if !known {
		return st.Min, st.Max, false
	}
	low, high = max(st.Min, o[0]), min(st.Max, o[1])
	if low > high {
		return st.Min, st.Max, true
	}
	return low, high, false
}

// part is what one piece brings, worked out once however often it is combined.
type part struct {
	item              domain.Item
	fit, season, rest float64 // 0 to 1
	hue               int     // -1: neutral
	dark              bool
}

func newPart(i domain.Item, lastWorn map[int64]time.Time, q Request) part {
	low, high, _ := allowed(q)
	p := part{item: i, hue: -1, rest: 1}
	p.fit = max(0, 1-math.Abs(float64(i.Formality)-float64(low+high)/2)/2)
	switch {
	case len(i.Seasons) == 0:
		p.season = 0.5
	case slices.Contains(i.Seasons, q.Season):
		p.season = 1
	}
	if last, worn := lastWorn[i.ID]; worn {
		p.rest = min(1, max(0, float64(daysBetween(last, q.Day)-3)/11))
	}
	if len(i.Colours) > 0 {
		if c, ok := domain.ColourByID(i.Colours[0]); ok {
			p.dark = c.Dark
			if !c.Neutral {
				p.hue = c.Hue
			}
		}
	}
	return p
}

// daysBetween counts calendar days, whatever the hour.
func daysBetween(from, to time.Time) int {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(day(to).Sub(day(from)).Hours() / 24)
}

func points(parts []part, q Request) Points {
	var fit, season, rest float64
	var hues [16]int
	strong, dark, favourite := 0, 0, false
	for _, p := range parts {
		fit, season, rest = fit+p.fit, season+p.season, rest+p.rest
		favourite = favourite || p.item.Favourite
		if p.dark {
			dark++
		}
		if p.hue >= 0 && strong < len(hues) && !slices.Contains(hues[:strong], p.hue) {
			hues[strong] = p.hue
			strong++
		}
	}
	n := float64(len(parts))
	if n == 0 {
		return Points{}
	}
	out := Points{
		Fit: int(math.Round(40 * fit / n)), Season: int(math.Round(20 * season / n)), Rest: int(math.Round(15 * rest / n)),
	}
	switch {
	case strong < 2 || strong == 2 && gotogether(hues[0], hues[1]):
		out.Colour = 20
	case strong == 2:
		out.Colour = 10
	}
	if favourite {
		out.Extra = 3
	}
	if q.Time != "evening" || dark*2 >= len(parts) {
		out.Extra += 2
	}
	out.Total = out.Fit + out.Season + out.Colour + out.Rest + out.Extra
	return out
}

// gotogether: neighbours or opposites on the colour wheel.
func gotogether(a, b int) bool {
	d := max(a-b, b-a)
	d = min(d, 360-d)
	return d <= 40 || d >= 150
}

// Score judges any set of pieces, also ones the rules would never suggest.
func Score(pieces []domain.Item, lastWorn map[int64]time.Time, q Request) Scored {
	parts := make([]part, len(pieces))
	for n, i := range pieces {
		parts[n] = newPart(i, lastWorn, q)
	}
	return scored(parts, lastWorn, q)
}

func scored(parts []part, lastWorn map[int64]time.Time, q Request) Scored {
	s := Scored{Items: []domain.Item{}, Points: points(parts, q)}
	for _, p := range parts {
		s.Items = append(s.Items, p.item)
	}
	s.Reasons = reasons(s, lastWorn, q)
	return s
}

// reasons says why, in at most three lines: what is wrong first, because it is
// what a person would want to know, then the strongest points.
func reasons(s Scored, lastWorn map[int64]time.Time, q Request) []string {
	var bad []string
	type good struct {
		share float64
		text  string
	}
	var goods []good
	low, high, unusual := allowed(q)
	if unusual {
		st, _ := domain.StyleByID(q.Style)
		bad = append(bad, fmt.Sprintf("%s is unusual for %s", st.Label, occasionWord(q.Occasion)))
	}

	if text, clash := colourReason(s); clash {
		bad = append(bad, text)
	} else if text != "" {
		goods = append(goods, good{1, text})
	}

	under, over, off, marked := false, false, false, true
	rested, worn := math.MaxInt, false
	for _, i := range s.Items {
		under, over = under || i.Formality < low, over || i.Formality > high
		off = off || len(i.Seasons) > 0 && !slices.Contains(i.Seasons, q.Season)
		marked = marked && len(i.Seasons) > 0
		if last, ok := lastWorn[i.ID]; ok {
			worn, rested = true, min(rested, daysBetween(last, q.Day))
		}
	}
	switch {
	case under && over:
		bad = append(bad, "Mixes casual and formal")
	case under:
		bad = append(bad, "Partly too casual for this")
	case over:
		bad = append(bad, "Partly too formal for this")
	case !unusual:
		st, _ := domain.StyleByID(q.Style)
		goods = append(goods, good{float64(s.Points.Fit) / 40, fmt.Sprintf("%s, and right for %s", st.Label, occasionWord(q.Occasion))})
	}
	switch {
	case off:
		bad = append(bad, "Not all of it is for "+q.Season)
	case marked:
		goods = append(goods, good{1, "Right for " + q.Season})
	default:
		goods = append(goods, good{float64(s.Points.Season) / 20, "Fine for " + q.Season})
	}
	switch {
	case !worn:
		goods = append(goods, good{0.9, "Not worn yet"})
	case rested <= 3:
		bad = append(bad, "Partly worn in the last 3 days")
	case rested >= 14:
		goods = append(goods, good{0.95, fmt.Sprintf("Not worn for %d weeks", rested/7)})
	default:
		goods = append(goods, good{float64(s.Points.Rest) / 15, fmt.Sprintf("Not worn for %d days", rested)})
	}

	slices.SortStableFunc(goods, func(a, b good) int { return cmp.Compare(b.share, a.share) })
	for _, g := range goods {
		bad = append(bad, g.text)
	}
	return bad[:min(3, len(bad))]
}

func occasionWord(o string) string {
	switch o {
	case "everyday":
		return "every day"
	case "date", "party", "ceremony":
		return "a " + o
	}
	return o
}

func colourReason(s Scored) (text string, clash bool) {
	var all, strong []string
	for _, i := range s.Items {
		if len(i.Colours) == 0 {
			continue
		}
		c, ok := domain.ColourByID(i.Colours[0])
		if !ok || slices.Contains(all, c.Label) {
			continue
		}
		all = append(all, c.Label)
		if !c.Neutral {
			strong = append(strong, c.Label)
		}
	}
	switch {
	case s.Points.Colour == 0 && len(strong) == 3:
		return "Three strong colours", true
	case s.Points.Colour == 0:
		return "Many strong colours", true
	case s.Points.Colour < 20:
		return fmt.Sprintf("%s and %s compete", strong[0], strings.ToLower(strong[1])), true
	case len(all) == 0:
		return "", false
	case len(all) == 1:
		return "All " + strings.ToLower(all[0]), false
	case len(all) == 2:
		return fmt.Sprintf("%s and %s go together", all[0], strings.ToLower(all[1])), false
	}
	return "The colours go together", false
}
