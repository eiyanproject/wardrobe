// Package domain is the fixed lists everything else uses, and what a piece of
// clothing is.
package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	Slots     = []string{"top", "bottom", "onepiece", "outerwear", "shoes", "belt", "bag", "hat", "tie", "scarf"}
	Seasons   = []string{"spring", "summer", "autumn", "winter"}
	Occasions = []string{"work", "everyday", "date", "party", "ceremony", "travel", "sport", "home"}
	Times     = []string{"morning", "day", "evening"}
	Patterns  = []string{"plain", "striped", "checked", "printed", "floral", "dotted"}
)

// Style is a range of formality, 1 (casual) to 5 (formal).
type Style struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
}

var Styles = []Style{{"casual", "Casual", 1, 2}, {"smart", "Smart", 3, 4}, {"formal", "Formal", 4, 5}}

func StyleByID(id string) (Style, bool) {
	i := slices.IndexFunc(Styles, func(s Style) bool { return s.ID == id })
	if i < 0 {
		return Style{}, false
	}
	return Styles[i], true
}

// Type is a kind of clothing with the values it usually has. No seasons means
// all year.
type Type struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Slot      string   `json:"slot"`
	Formality int      `json:"formality"`
	Seasons   []string `json:"seasons"`
}

var (
	allYear    = []string{}
	mild       = []string{"spring", "summer", "autumn"}
	cool       = []string{"spring", "autumn"}
	notSummer  = []string{"spring", "autumn", "winter"}
	cold       = []string{"autumn", "winter"}
	summerOnly = []string{"summer"}
)

var Types = []Type{
	{"tshirt", "T-shirt", "top", 1, mild},
	{"polo", "Polo shirt", "top", 2, mild},
	{"shirt", "Shirt", "top", 3, allYear},
	{"dress_shirt", "Dress shirt", "top", 5, allYear},
	{"sweater", "Sweater", "top", 3, cold},
	{"sweatshirt", "Sweatshirt", "top", 1, notSummer},
	{"jeans", "Jeans", "bottom", 2, allYear},
	{"chinos", "Chinos", "bottom", 3, allYear},
	{"trousers", "Dress trousers", "bottom", 4, allYear},
	{"shorts", "Shorts", "bottom", 1, summerOnly},
	{"skirt", "Skirt", "bottom", 3, allYear},
	{"dress", "Dress", "onepiece", 4, allYear},
	{"jacket", "Jacket", "outerwear", 2, cool},
	{"blazer", "Blazer", "outerwear", 4, notSummer},
	{"suit_jacket", "Suit jacket", "outerwear", 5, allYear},
	{"coat", "Coat", "outerwear", 4, cold},
	{"sneakers", "Sneakers", "shoes", 2, allYear},
	{"sports_shoes", "Sports shoes", "shoes", 1, allYear},
	{"loafers", "Loafers", "shoes", 3, allYear},
	{"dress_shoes", "Dress shoes", "shoes", 5, allYear},
	{"boots", "Boots", "shoes", 3, cold},
	{"sandals", "Sandals", "shoes", 1, summerOnly},
	{"belt", "Belt", "belt", 3, allYear},
	{"bag", "Bag", "bag", 3, allYear},
	{"hat", "Hat", "hat", 2, allYear},
	{"tie", "Tie", "tie", 5, allYear},
	{"scarf", "Scarf", "scarf", 3, cold},
}

func TypeByID(id string) (Type, bool) {
	i := slices.IndexFunc(Types, func(t Type) bool { return t.ID == id })
	if i < 0 {
		return Type{}, false
	}
	return Types[i], true
}

// Colour is a named colour. Neutral ones go with anything; Hue (0-359) places
// the others on the colour wheel.
type Colour struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Hex     string `json:"hex"`
	Neutral bool   `json:"neutral"`
	Dark    bool   `json:"dark"`
	Hue     int    `json:"hue"`
}

var Colours = []Colour{
	{"black", "Black", "#1C1C1E", true, true, 0},
	{"white", "White", "#FFFFFF", true, false, 0},
	{"grey", "Grey", "#8E9196", true, false, 0},
	{"navy", "Navy", "#1F2A4D", true, true, 0},
	{"beige", "Beige", "#D9C7A6", true, false, 0},
	{"brown", "Brown", "#6B4630", true, true, 0},
	{"red", "Red", "#C62F2F", false, false, 0},
	{"burgundy", "Burgundy", "#6E1F33", false, true, 345},
	{"pink", "Pink", "#EDA4B8", false, false, 340},
	{"orange", "Orange", "#E07B2C", false, false, 30},
	{"yellow", "Yellow", "#EBC83B", false, false, 55},
	{"olive", "Olive", "#666B35", false, true, 75},
	{"green", "Green", "#2F8050", false, false, 130},
	{"teal", "Teal", "#1F8285", false, false, 180},
	{"blue", "Blue", "#3B73C4", false, false, 215},
	{"purple", "Purple", "#6F4A9E", false, false, 280},
}

func ColourByID(id string) (Colour, bool) {
	i := slices.IndexFunc(Colours, func(c Colour) bool { return c.ID == id })
	if i < 0 {
		return Colour{}, false
	}
	return Colours[i], true
}

// Item is one piece of clothing. The first colour is the main one; no seasons
// means all year, no occasions means any.
type Item struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Slot       string     `json:"slot"`
	Formality  int        `json:"formality"`
	Pattern    string     `json:"pattern"`
	Favourite  bool       `json:"favourite"`
	Notes      string     `json:"notes"`
	Size       string     `json:"size"`
	Brand      string     `json:"brand"`
	Material   string     `json:"material"`
	Colours    []string   `json:"colours"`
	Seasons    []string   `json:"seasons"`
	Occasions  []string   `json:"occasions"`
	RetiredAt  *time.Time `json:"retired_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	PhotoID    *int64     `json:"photo_id"`
	CutoutID   *int64     `json:"cutout_id"`
	PlainPhoto bool       `json:"plain_photo"` // show the photo on the canvas, not the cut-out
}

// Fill completes what the caller left out from the item's type. Seasons are
// left out when nil; an empty list means all year.
func (i Item) Fill() Item {
	t, ok := TypeByID(i.Type)
	if !ok {
		return i
	}
	if i.Slot == "" {
		i.Slot = t.Slot
	}
	if i.Formality == 0 {
		i.Formality = t.Formality
	}
	if i.Seasons == nil {
		i.Seasons = t.Seasons
	}
	if i.Pattern == "" {
		i.Pattern = "plain"
	}
	i.Name = strings.TrimSpace(i.Name)
	if i.Name == "" && len(i.Colours) > 0 {
		if c, ok := ColourByID(i.Colours[0]); ok {
			label := t.Label
			if label[1] != '-' { // T-shirt keeps its capital
				label = strings.ToLower(label[:1]) + label[1:]
			}
			i.Name = c.Label + " " + label
		}
	}
	return i
}

// Validate returns a message for each field that is wrong.
func (i Item) Validate() map[string]string {
	bad := map[string]string{}
	t, known := TypeByID(i.Type)
	switch {
	case i.Type == "":
		bad["type"] = "Choose what it is."
	case !known:
		bad["type"] = "That is not a type this app knows."
	case i.Slot != t.Slot:
		bad["slot"] = "That does not fit the type."
	}
	switch {
	case len(i.Colours) == 0:
		bad["colours"] = "Choose a main colour."
	case len(i.Colours) > 3:
		bad["colours"] = "Choose at most three colours."
	}
	for n, c := range i.Colours {
		if _, ok := ColourByID(c); !ok {
			bad["colours"] = "That is not a colour this app knows."
		} else if slices.Contains(i.Colours[:n], c) {
			bad["colours"] = "Choose each colour once."
		}
	}
	if i.Formality < 1 || i.Formality > 5 {
		bad["formality"] = "Choose a number from 1 to 5."
	}
	oneOf := func(field string, list []string, values ...string) {
		for _, v := range values {
			if !slices.Contains(list, v) {
				bad[field] = "Choose from the list."
			}
		}
	}
	oneOf("pattern", Patterns, i.Pattern)
	oneOf("seasons", Seasons, i.Seasons...)
	oneOf("occasions", Occasions, i.Occasions...)
	short := func(field, value string, most int) {
		if utf8.RuneCountInString(value) > most {
			bad[field] = fmt.Sprintf("Use at most %d characters.", most)
		}
	}
	short("name", i.Name, 80)
	short("notes", i.Notes, 1000)
	short("size", i.Size, 80)
	short("brand", i.Brand, 80)
	short("material", i.Material, 80)
	return bad
}
