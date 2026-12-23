package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestEveryTypeIsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, ty := range Types {
		if seen[ty.ID] {
			t.Errorf("%s is listed twice", ty.ID)
		}
		seen[ty.ID] = true
		if ty.Label == "" || !slices.Contains(Slots, ty.Slot) || ty.Formality < 1 || ty.Formality > 5 {
			t.Errorf("bad type %+v", ty)
		}
		for _, s := range ty.Seasons {
			if !slices.Contains(Seasons, s) {
				t.Errorf("%s: unknown season %s", ty.ID, s)
			}
		}
	}
	if len(Types) != 27 || len(Colours) != 16 {
		t.Errorf("%d types, %d colours", len(Types), len(Colours))
	}
	for _, s := range Slots {
		if !slices.ContainsFunc(Types, func(ty Type) bool { return ty.Slot == s }) {
			t.Errorf("slot %s has no type", s)
		}
	}
}

func good() Item {
	return Item{Name: "Navy shirt", Type: "shirt", Slot: "top", Formality: 3, Pattern: "plain", Colours: []string{"navy"}}
}

func TestValidate(t *testing.T) {
	if bad := good().Validate(); len(bad) != 0 {
		t.Fatalf("a good item was refused: %v", bad)
	}
	for name, c := range map[string]struct {
		field  string
		change func(*Item)
	}{
		"no type":          {"type", func(i *Item) { i.Type = "" }},
		"unknown type":     {"type", func(i *Item) { i.Type = "spaceship" }},
		"no colour":        {"colours", func(i *Item) { i.Colours = nil }},
		"unknown colour":   {"colours", func(i *Item) { i.Colours = []string{"infrared"} }},
		"colour twice":     {"colours", func(i *Item) { i.Colours = []string{"navy", "navy"} }},
		"four colours":     {"colours", func(i *Item) { i.Colours = []string{"navy", "red", "blue", "pink"} }},
		"formality low":    {"formality", func(i *Item) { i.Formality = 0 }},
		"formality high":   {"formality", func(i *Item) { i.Formality = 6 }},
		"unknown season":   {"seasons", func(i *Item) { i.Seasons = []string{"monsoon"} }},
		"unknown occasion": {"occasions", func(i *Item) { i.Occasions = []string{"heist"} }},
		"unknown pattern":  {"pattern", func(i *Item) { i.Pattern = "tartanish" }},
		"wrong slot":       {"slot", func(i *Item) { i.Slot = "shoes" }},
		"long name":        {"name", func(i *Item) { i.Name = strings.Repeat("a", 81) }},
		"long notes":       {"notes", func(i *Item) { i.Notes = strings.Repeat("a", 1001) }},
		"long size":        {"size", func(i *Item) { i.Size = strings.Repeat("a", 81) }},
		"long brand":       {"brand", func(i *Item) { i.Brand = strings.Repeat("a", 81) }},
		"long material":    {"material", func(i *Item) { i.Material = strings.Repeat("a", 81) }},
	} {
		i := good()
		c.change(&i)
		bad := i.Validate()
		if len(bad) != 1 || bad[c.field] == "" {
			t.Errorf("%s: %v", name, bad)
		}
	}
}

func TestNameLengthCountsCharactersNotBytes(t *testing.T) {
	i := good()
	i.Name = strings.Repeat("服", 80)
	if bad := i.Validate(); len(bad) != 0 {
		t.Fatalf("%v", bad)
	}
}

func TestFillFromType(t *testing.T) {
	i := Item{Type: "coat", Colours: []string{"grey"}}.Fill()
	if i.Slot != "outerwear" || i.Formality != 4 || !slices.Equal(i.Seasons, []string{"autumn", "winter"}) || i.Pattern != "plain" || i.Name != "Grey coat" {
		t.Fatalf("%+v", i)
	}
	i = Item{Type: "coat", Colours: []string{"grey"}, Formality: 5, Seasons: []string{}, Name: "Dad's"}.Fill()
	if i.Formality != 5 || len(i.Seasons) != 0 || i.Name != "Dad's" {
		t.Fatalf("the caller's values were replaced: %+v", i)
	}
	if n := (Item{Type: "tshirt", Colours: []string{"white"}}).Fill().Name; n != "White T-shirt" {
		t.Fatalf("%q", n)
	}
}
