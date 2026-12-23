package outfit

import (
	"cmp"
	"encoding/binary"
	"hash/fnv"
	"slices"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

const (
	most    = 3  // outfits in an answer
	perSlot = 12 // pieces of a slot that are combined; keeps 500 items fast
	apart   = 2  // pieces in which two outfits must differ
)

type Answer struct {
	Outfits  []Scored `json:"outfits"`
	Missing  []string `json:"missing"`  // slots without a piece in the wanted style
	Style    string   `json:"style"`    // of the outfits
	Fallback bool     `json:"fallback"` // not the style that was asked for
	// Why says of a missing slot that there are clothes for it in that style,
	// only not for this "season" or this "occasion".
	Why map[string]string `json:"why"`
}

type Candidate struct {
	ItemIDs []int64 `json:"item_ids"`
	Points  Points  `json:"points"`
}

// nearest are the styles to try when the wanted one is not possible.
var nearest = map[string][]string{
	"casual": {"smart", "formal"}, "smart": {"casual", "formal"}, "formal": {"smart", "casual"},
}

func Suggest(items []domain.Item, lastWorn map[int64]time.Time, q Request) Answer {
	a, _ := suggest(items, lastWorn, q)
	return a
}

// Explain also lists every combination that was judged, the best first.
func Explain(items []domain.Item, lastWorn map[int64]time.Time, q Request) (Answer, []Candidate) {
	a, all := suggest(items, lastWorn, q)
	out := make([]Candidate, len(all))
	for n, c := range all {
		ids := make([]int64, len(c.parts()))
		for i, p := range c.parts() {
			ids[i] = p.item.ID
		}
		slices.Sort(ids)
		out[n] = Candidate{ids, c.points}
	}
	return a, out
}

func suggest(items []domain.Item, lastWorn map[int64]time.Time, q Request) (Answer, []combination) {
	all, missing := inStyle(items, lastWorn, q)
	a := Answer{Outfits: []Scored{}, Missing: missing, Style: q.Style, Why: why(items, missing, q)}
	// Styles that suit the occasion come before ones that would look odd there.
	odd := func(style string) int {
		if _, _, unusual := allowed(Request{Occasion: q.Occasion, Style: style}); unusual {
			return 1
		}
		return 0
	}
	next := slices.Clone(nearest[q.Style])
	slices.SortStableFunc(next, func(a, b string) int { return odd(a) - odd(b) })
	for _, style := range next {
		if len(all) > 0 {
			break
		}
		q.Style = style
		if all, _ = inStyle(items, lastWorn, q); len(all) > 0 {
			a.Style, a.Fallback = style, true
		}
	}
	var chosen []combination
	for _, c := range all {
		if len(chosen) == most {
			break
		}
		if !slices.ContainsFunc(chosen, func(o combination) bool { return difference(c, o) < apart }) {
			chosen = append(chosen, c)
			a.Outfits = append(a.Outfits, scored(c.parts(), lastWorn, q))
		}
	}
	return a, all
}

// inStyle looks for clothes that suit the occasion too. If they do not make an
// outfit, anything of the wanted style will do, before another style is tried.
func inStyle(items []domain.Item, lastWorn map[int64]time.Time, q Request) ([]combination, []string) {
	low, high, _ := allowed(q)
	if all, missing := combine(items, lastWorn, q, low, high); len(all) > 0 {
		return all, missing
	}
	st, _ := domain.StyleByID(q.Style)
	return combine(items, lastWorn, q, st.Min, st.Max)
}

func why(items []domain.Item, missing []string, q Request) map[string]string {
	out := map[string]string{}
	st, _ := domain.StyleByID(q.Style)
	for _, i := range items {
		if i.RetiredAt != nil || i.Formality < st.Min || i.Formality > st.Max || !slices.Contains(missing, i.Slot) {
			continue
		}
		if !inSeason(i, q) {
			out[i.Slot] = "season"
		} else if out[i.Slot] == "" {
			out[i.Slot] = "occasion"
		}
	}
	return out
}

func inSeason(i domain.Item, q Request) bool {
	return len(i.Seasons) == 0 || slices.Contains(i.Seasons, q.Season)
}

// combination is a possible outfit. An array, so 20,000 of them stay cheap.
type combination struct {
	pieces [4]*part
	n      int
	points Points
	tie    uint64
}

func (c combination) parts() []part {
	out := make([]part, c.n)
	for i := range c.n {
		out[i] = *c.pieces[i]
	}
	return out
}

func difference(a, b combination) int {
	same := 0
	for _, x := range a.pieces[:a.n] {
		if slices.ContainsFunc(b.pieces[:b.n], func(y *part) bool { return x.item.ID == y.item.ID }) {
			same++
		}
	}
	return max(a.n, b.n) - same
}

// combine builds every outfit from clothes between two formalities, the best
// first, and names the slots that have nothing suitable.
func combine(items []domain.Item, lastWorn map[int64]time.Time, q Request, low, high int) ([]combination, []string) {
	slots := map[string][]*part{}
	for _, i := range items {
		if i.RetiredAt != nil || i.Formality < low || i.Formality > high || !inSeason(i, q) ||
			len(i.Occasions) > 0 && !slices.Contains(i.Occasions, q.Occasion) {
			continue
		}
		p := newPart(i, lastWorn, q)
		slots[i.Slot] = append(slots[i.Slot], &p)
	}
	for slot, ps := range slots {
		slices.SortFunc(ps, func(a, b *part) int {
			return cmp.Or(cmp.Compare(b.alone(), a.alone()),
				cmp.Compare(tie(q.Day, a.item.ID), tie(q.Day, b.item.ID)), cmp.Compare(a.item.ID, b.item.ID))
		})
		slots[slot] = ps[:min(perSlot, len(ps))]
	}

	missing := []string{}
	if len(slots["onepiece"]) == 0 {
		for _, s := range []string{"top", "bottom"} {
			if len(slots[s]) == 0 {
				missing = append(missing, s)
			}
		}
	}
	if len(slots["shoes"]) == 0 {
		missing = append(missing, "shoes")
	}
	if len(missing) > 0 {
		return nil, missing
	}

	outer := []*part{nil}
	if (q.Season == "autumn" || q.Season == "winter" || q.Time == "evening") && len(slots["outerwear"]) > 0 {
		outer = slots["outerwear"]
	}
	var all []combination
	add := func(ps ...*part) {
		var c combination
		var flat [4]part
		var ids [4]int64
		for _, p := range ps {
			if p != nil {
				c.pieces[c.n], flat[c.n], ids[c.n] = p, *p, p.item.ID
				c.n++
			}
		}
		c.points = points(flat[:c.n], q)
		c.tie = tie(q.Day, ids[:c.n]...)
		all = append(all, c)
	}
	for _, shoes := range slots["shoes"] {
		for _, coat := range outer {
			for _, top := range slots["top"] {
				for _, bottom := range slots["bottom"] {
					add(top, bottom, shoes, coat)
				}
			}
			for _, one := range slots["onepiece"] {
				add(one, shoes, coat)
			}
		}
	}
	slices.SortFunc(all, func(a, b combination) int {
		return cmp.Or(cmp.Compare(b.points.Total, a.points.Total), cmp.Compare(a.tie, b.tie))
	})
	return all, missing
}

// alone is what the piece earns whatever it is worn with.
func (p part) alone() float64 {
	v := 40*p.fit + 20*p.season + 15*p.rest
	if p.item.Favourite {
		v += 3
	}
	return v
}

// tie puts equals in an order that is fixed for the day and new the next.
func tie(day time.Time, ids ...int64) uint64 {
	h := fnv.New64a()
	b := binary.LittleEndian.AppendUint64(nil, uint64(day.Year()*1000+day.YearDay()))
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, uint64(id))
	}
	_, _ = h.Write(b)
	return h.Sum64()
}
