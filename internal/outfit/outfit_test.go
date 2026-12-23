package outfit

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

var today = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

func ago(days int) time.Time { return today.AddDate(0, 0, -days) }

func piece(id int64, typ, colour string, seasons ...string) domain.Item {
	if seasons == nil {
		seasons = []string{}
	}
	return domain.Item{ID: id, Type: typ, Colours: []string{colour}, Seasons: seasons}.Fill()
}

func ask(occasion, style string) Request {
	return Request{Occasion: occasion, Style: style, Time: "day", Season: "winter", Day: today}
}

func ids(items []domain.Item) []int64 {
	out := []int64{}
	for _, i := range items {
		out = append(out, i.ID)
	}
	slices.Sort(out)
	return out
}

func bySlot(t *testing.T, items []domain.Item) map[string]domain.Item {
	t.Helper()
	m := map[string]domain.Item{}
	for _, i := range items {
		if _, twice := m[i.Slot]; twice {
			t.Fatalf("two pieces for %s", i.Slot)
		}
		m[i.Slot] = i
	}
	return m
}

// wardrobe is n items that go round all types and colours.
func wardrobe(n int) []domain.Item {
	out := []domain.Item{}
	for i := range n {
		out = append(out, piece(int64(i+1), domain.Types[i%len(domain.Types)].ID, domain.Colours[(i*7)%len(domain.Colours)].ID))
	}
	return out
}

func TestEveryOccasionAndStyle(t *testing.T) {
	items := wardrobe(30)
	for _, occasion := range domain.Occasions {
		for _, st := range domain.Styles {
			q := ask(occasion, st.ID)
			a := Suggest(items, nil, q)
			if len(a.Outfits) == 0 || len(a.Outfits) > 3 {
				t.Errorf("%s %s: %d outfits", occasion, st.ID, len(a.Outfits))
			}
			if a.Fallback == (a.Style == st.ID) || a.Fallback != (len(a.Missing) > 0) {
				t.Errorf("%s %s: style %s, fallback %v, missing %v", occasion, st.ID, a.Style, a.Fallback, a.Missing)
			}
			used, _ := domain.StyleByID(a.Style)
			low, high := used.Min, used.Max
			for _, o := range a.Outfits {
				m := bySlot(t, o.Items)
				_, top := m["top"]
				_, bottom := m["bottom"]
				_, one := m["onepiece"]
				_, shoes := m["shoes"]
				if !shoes || top != bottom || top == one {
					t.Errorf("%s %s: not an outfit: %v", occasion, st.ID, m)
				}
				for _, i := range o.Items {
					if i.Formality < low || i.Formality > high {
						t.Errorf("%s %s: %s is outside %d-%d", occasion, st.ID, i.Name, low, high)
					}
					if slices.Contains([]string{"belt", "bag", "hat", "tie", "scarf"}, i.Slot) {
						t.Errorf("suggested a %s", i.Slot)
					}
				}
				if len(o.Reasons) == 0 || len(o.Reasons) > 3 {
					t.Errorf("reasons: %v", o.Reasons)
				}
			}
		}
	}
}

func TestPoints(t *testing.T) {
	shirt, trousers, loafers := piece(1, "shirt", "white"), piece(2, "trousers", "navy", "winter"), piece(3, "loafers", "brown")
	worn := map[int64]time.Time{1: ago(3), 2: ago(14)}
	q := ask("work", "smart") // 3-4, middle 3.5
	want := Points{Fit: 30, Season: 13, Colour: 20, Rest: 10, Extra: 2, Total: 75}
	if got := Score([]domain.Item{shirt, trousers, loafers}, worn, q).Points; got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	one := func(p domain.Item, last int, q Request) Points {
		m := map[int64]time.Time{}
		if last >= 0 {
			m[p.ID] = ago(last)
		}
		return Score([]domain.Item{p}, m, q).Points
	}
	for name, c := range map[string]struct{ got, want int }{
		"casual at work is only 2":     {one(piece(1, "jeans", "navy"), -1, ask("work", "casual")).Fit, 40},
		"far too formal is never < 0":  {one(piece(1, "dress_shoes", "black"), -1, ask("sport", "casual")).Fit, 0},
		"marked for this season":       {one(piece(1, "coat", "grey", "winter"), -1, q).Season, 20},
		"all year":                     {one(piece(1, "coat", "grey"), -1, q).Season, 10},
		"marked for another season":    {one(piece(1, "coat", "grey", "summer"), -1, q).Season, 0},
		"worn today":                   {one(shirt, 0, q).Rest, 0},
		"worn 8 days ago":              {one(shirt, 8, q).Rest, 7}, // 15 x 5/11
		"never worn":                   {one(shirt, -1, q).Rest, 15},
		"favourite by day":             {one(domain.Item{Type: "shirt", Formality: 3, Favourite: true, Colours: []string{"white"}}, -1, q).Extra, 5},
		"light clothes in the evening": {one(shirt, -1, Request{Occasion: "work", Style: "smart", Time: "evening", Season: "winter", Day: today}).Extra, 0},
		"dark clothes in the evening":  {one(trousers, -1, Request{Occasion: "work", Style: "smart", Time: "evening", Season: "winter", Day: today}).Extra, 2},
	} {
		if c.got != c.want {
			t.Errorf("%s: %d, want %d", name, c.got, c.want)
		}
	}

	colours := func(cs ...string) int {
		var ps []domain.Item
		for n, c := range cs {
			ps = append(ps, piece(int64(n+1), "shirt", c))
		}
		return Score(ps, nil, q).Points.Colour
	}
	for _, c := range []struct {
		cs   []string
		want int
	}{
		{[]string{"white", "navy", "grey"}, 20}, {[]string{"red", "navy", "red"}, 20},
		{[]string{"red", "burgundy"}, 20}, // 15 degrees, over the top of the wheel
		{[]string{"red", "teal"}, 20},     // opposite
		{[]string{"pink", "green"}, 20},   // 150 exactly
		{[]string{"red", "green"}, 10}, {[]string{"red", "green", "blue"}, 0},
	} {
		if got := colours(c.cs...); got != c.want {
			t.Errorf("%v: %d, want %d", c.cs, got, c.want)
		}
	}
	two := piece(1, "shirt", "white")
	two.Colours = []string{"white", "red", "green"}
	if got := Score([]domain.Item{two, piece(2, "jeans", "blue")}, nil, q).Points.Colour; got != 20 {
		t.Errorf("only main colours count: %d", got)
	}
}

func TestReasons(t *testing.T) {
	set := func(a, b, c string) []domain.Item {
		return []domain.Item{piece(1, "shirt", a, "winter"), piece(2, "chinos", b, "winter"), piece(3, "loafers", c, "winter")}
	}
	old := map[int64]time.Time{1: ago(15), 2: ago(40), 3: ago(20)}
	for _, c := range []struct {
		name   string
		pieces []domain.Item
		worn   map[int64]time.Time
		q      Request
		want   string
	}{
		{"colours", set("white", "navy", "navy"), nil, ask("work", "smart"), "White and navy go together"},
		{"season", set("white", "navy", "navy"), nil, ask("work", "smart"), "Right for winter"},
		{"rest", set("white", "navy", "navy"), old, ask("work", "smart"), "Not worn for 2 weeks"},
		{"clash", set("red", "green", "blue"), nil, ask("work", "smart"), "Three strong colours"},
		{"two that compete", set("red", "green", "white"), nil, ask("work", "smart"), "Red and green compete"},
		{"unusual", set("white", "navy", "navy"), nil, ask("sport", "formal"), "Formal is unusual for sport"},
		{"too casual", []domain.Item{piece(1, "tshirt", "white", "winter")}, nil, ask("work", "formal"), "Partly too casual for this"},
		{"too formal", []domain.Item{piece(1, "tie", "white", "winter")}, nil, ask("home", "casual"), "Partly too formal for this"},
		{"wrong season", []domain.Item{piece(1, "shirt", "white", "summer")}, nil, ask("work", "smart"), "Not all of it is for winter"},
		{"just worn", set("white", "navy", "navy"), map[int64]time.Time{2: ago(1)}, ask("work", "smart"), "Partly worn in the last 3 days"},
	} {
		if got := Score(c.pieces, c.worn, c.q).Reasons; !slices.Contains(got, c.want) || len(got) > 3 {
			t.Errorf("%s: %q not in %q", c.name, c.want, got)
		}
	}
}

func TestMissingShoes(t *testing.T) {
	items := []domain.Item{piece(1, "dress_shirt", "white"), piece(2, "trousers", "navy"), piece(3, "shirt", "blue"), piece(4, "loafers", "brown")}
	a := Suggest(items, nil, ask("work", "formal"))
	if !slices.Equal(a.Missing, []string{"shoes"}) || !a.Fallback || a.Style != "smart" || len(a.Outfits) != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestSmallWardrobe(t *testing.T) {
	q := ask("everyday", "casual")
	a := Suggest(nil, nil, q)
	if len(a.Outfits) != 0 || !slices.Equal(a.Missing, []string{"top", "bottom", "shoes"}) || a.Fallback || a.Style != "casual" {
		t.Fatalf("empty: %+v", a)
	}
	items := []domain.Item{piece(1, "tshirt", "white"), piece(2, "jeans", "navy"), piece(3, "sneakers", "white")}
	if a = Suggest(items, nil, q); len(a.Outfits) != 1 || len(a.Missing) != 0 {
		t.Fatalf("one of each: %+v", a)
	}
	items = append(items, piece(4, "polo", "navy"))
	if a = Suggest(items, nil, q); len(a.Outfits) != 1 {
		t.Fatalf("two outfits that differ by one piece: %+v", a)
	}
	items = append(items, piece(5, "jeans", "grey"))
	if a = Suggest(items, nil, q); len(a.Outfits) != 2 {
		t.Fatalf("want two different ones: %+v", a)
	}
}

func TestLeftOut(t *testing.T) {
	base := []domain.Item{piece(1, "tshirt", "white"), piece(2, "jeans", "navy"), piece(3, "sneakers", "white")}
	for name, change := range map[string]func(*domain.Item){
		"retired":        func(i *domain.Item) { i.RetiredAt = &today },
		"other season":   func(i *domain.Item) { i.Seasons = []string{"summer"} },
		"other occasion": func(i *domain.Item) { i.Occasions = []string{"sport"} },
	} {
		items := slices.Clone(base)
		change(&items[0])
		if a := Suggest(items, nil, ask("everyday", "casual")); len(a.Outfits) != 0 || !slices.Equal(a.Missing, []string{"top"}) {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

func TestDress(t *testing.T) {
	items := []domain.Item{piece(1, "dress", "navy"), piece(2, "dress_shoes", "black")}
	a := Suggest(items, nil, ask("party", "formal"))
	if len(a.Outfits) != 1 || !slices.Equal(ids(a.Outfits[0].Items), []int64{1, 2}) || len(a.Missing) != 0 {
		t.Fatalf("%+v", a)
	}
}

func TestOuterwear(t *testing.T) {
	items := []domain.Item{piece(1, "tshirt", "white"), piece(2, "jeans", "navy"), piece(3, "sneakers", "white"), piece(4, "jacket", "olive")}
	for _, c := range []struct {
		season, time string
		want         int
	}{{"winter", "day", 4}, {"autumn", "morning", 4}, {"summer", "evening", 4}, {"summer", "day", 3}, {"spring", "morning", 3}} {
		q := Request{Occasion: "everyday", Style: "casual", Time: c.time, Season: c.season, Day: today}
		if a := Suggest(items, nil, q); len(a.Outfits) != 1 || len(a.Outfits[0].Items) != c.want {
			t.Errorf("%s %s: %+v", c.season, c.time, a.Outfits)
		}
	}
}

func TestSameDaySameAnswer(t *testing.T) {
	items := wardrobe(120)
	q := ask("everyday", "smart")
	first := Suggest(items, nil, q)
	for range 5 {
		rand.Shuffle(len(items), func(a, b int) { items[a], items[b] = items[b], items[a] })
		later := q
		later.Day = today.Add(8 * time.Hour)
		if !reflect.DeepEqual(first, Suggest(items, nil, later)) {
			t.Fatal("the order of the items or the hour changed the answer")
		}
	}
	changed := false
	for d := 1; d <= 7; d++ {
		q.Day = today.AddDate(0, 0, d)
		changed = changed || !reflect.DeepEqual(first, Suggest(items, nil, q))
	}
	if !changed {
		t.Error("a week of the same outfits")
	}
}

func TestWornYesterdayDrops(t *testing.T) {
	items := []domain.Item{piece(1, "tshirt", "white"), piece(2, "tshirt", "white"), piece(3, "jeans", "navy"), piece(4, "sneakers", "white")}
	for _, worn := range []int64{1, 2} {
		a := Suggest(items, map[int64]time.Time{worn: ago(1)}, ask("everyday", "casual"))
		if slices.Contains(ids(a.Outfits[0].Items), worn) {
			t.Errorf("%d was worn yesterday", worn)
		}
	}
}

func TestDifferentOutfits(t *testing.T) {
	a := Suggest(wardrobe(200), nil, ask("everyday", "smart"))
	if len(a.Outfits) != 3 {
		t.Fatalf("%d", len(a.Outfits))
	}
	for i, x := range a.Outfits {
		for _, y := range a.Outfits[:i] {
			same := 0
			for _, id := range ids(x.Items) {
				if slices.Contains(ids(y.Items), id) {
					same++
				}
			}
			if max(len(x.Items), len(y.Items))-same < 2 {
				t.Errorf("too alike: %v %v", ids(x.Items), ids(y.Items))
			}
			if x.Points.Total > y.Points.Total {
				t.Error("a better outfit came later")
			}
		}
	}
}

func TestMomentEdges(t *testing.T) {
	for clock, want := range map[string]string{"04:59": "evening", "05:00": "morning", "10:59": "morning", "11:00": "day", "16:59": "day", "17:00": "evening"} {
		c, _ := time.Parse("15:04", clock)
		if got, _ := MomentAt(c); got != want {
			t.Errorf("%s: %s, want %s", clock, got, want)
		}
	}
	for date, want := range map[string]string{"2026-02-28": "winter", "2026-03-01": "spring", "2026-06-01": "summer", "2026-09-01": "autumn", "2026-11-30": "autumn", "2026-12-01": "winter"} {
		d, _ := time.Parse("2006-01-02", date)
		if _, got := MomentAt(d); got != want {
			t.Errorf("%s: %s, want %s", date, got, want)
		}
	}
	// 20:30 on 28 February in London is the morning of 1 March in Tokyo.
	utc := time.Date(2026, 2, 28, 20, 30, 0, 0, time.UTC)
	if tm, season := MomentAt(utc.In(time.FixedZone("JST", 9*3600))); tm != "morning" || season != "spring" {
		t.Errorf("time zone ignored: %s %s", tm, season)
	}
}

func TestExplainListsEveryCandidate(t *testing.T) {
	items := []domain.Item{piece(1, "tshirt", "white"), piece(2, "tshirt", "red"), piece(3, "jeans", "navy"), piece(4, "jeans", "grey"), piece(5, "sneakers", "white")}
	a, all := Explain(items, nil, ask("everyday", "casual"))
	if len(all) != 4 || !slices.Equal(all[0].ItemIDs, ids(a.Outfits[0].Items)) || all[0].Points != a.Outfits[0].Points {
		t.Fatalf("%+v", all)
	}
}

func TestFormalOffice(t *testing.T) {
	items := []domain.Item{piece(1, "dress_shirt", "white"), piece(2, "trousers", "navy"), piece(3, "dress_shoes", "black"), piece(4, "tshirt", "white"), piece(5, "jeans", "navy"), piece(6, "sneakers", "white")}
	for _, o := range []string{"work", "date"} {
		if a := Suggest(items, nil, ask(o, "formal")); a.Fallback || len(a.Outfits) != 1 || !slices.Equal(ids(a.Outfits[0].Items), []int64{1, 2, 3}) {
			t.Errorf("%s: %+v", o, a)
		}
	}
	// Nothing is exactly smart enough: a ceremony then gets formal, not casual.
	if a := Suggest(items, nil, ask("ceremony", "smart")); a.Style != "formal" || !a.Fallback {
		t.Errorf("%+v", a)
	}
}

// usual is one of each type, as the app fills it in.
func usual(types ...string) []domain.Item {
	out := []domain.Item{}
	for n, typ := range types {
		out = append(out, domain.Item{ID: int64(n + 1), Type: typ, Colours: []string{"navy"}}.Fill())
	}
	return out
}

func TestSportStaysCasual(t *testing.T) {
	items := usual("tshirt", "sweatshirt", "jeans", "shorts", "sneakers", "sports_shoes", "shirt", "chinos", "loafers")
	for _, season := range domain.Seasons {
		q := ask("sport", "casual")
		q.Season = season
		if a := Suggest(items, nil, q); a.Style != "casual" || a.Fallback || len(a.Outfits) == 0 {
			t.Errorf("%s: %+v", season, a)
		}
	}
}

func TestWholeStyleBeforeAnotherStyle(t *testing.T) {
	// Every day and smart meet at 3 only; trousers are 4, and still smart.
	items := usual("shirt", "trousers", "loafers", "tshirt", "jeans", "sneakers")
	a := Suggest(items, nil, ask("everyday", "smart"))
	if a.Style != "smart" || a.Fallback || len(a.Missing) != 0 || !slices.Equal(ids(a.Outfits[0].Items), []int64{1, 2, 3}) {
		t.Fatalf("%+v", a)
	}
	// With chinos there is no need to stretch.
	items = append(items, piece(7, "chinos", "navy"))
	for _, o := range Suggest(items, nil, ask("everyday", "smart")).Outfits {
		if slices.Contains(ids(o.Items), 2) {
			t.Error("stretched without need")
		}
	}
}

func TestMissingSaysWhy(t *testing.T) {
	items := usual("tshirt", "polo", "jeans", "sneakers")
	a := Suggest(items, nil, ask("everyday", "casual"))
	if !slices.Equal(a.Missing, []string{"top"}) || a.Why["top"] != "season" {
		t.Errorf("tops for other seasons: %+v", a)
	}
	items = usual("sweatshirt", "jeans")
	items[1].Occasions = []string{"home"}
	a = Suggest(items, nil, ask("everyday", "casual"))
	if !slices.Equal(a.Missing, []string{"bottom", "shoes"}) || a.Why["bottom"] != "occasion" || a.Why["shoes"] != "" {
		t.Errorf("%+v", a)
	}
}
