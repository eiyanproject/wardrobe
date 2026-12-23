package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func add(t *testing.T, s *Store, i domain.Item) domain.Item {
	t.Helper()
	got, err := s.CreateItem(context.Background(), i)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestItemRoundTrip(t *testing.T) {
	s, ctx := open(t), context.Background()
	in := domain.Item{Type: "shirt", Name: "Oxford", Colours: []string{"white", "blue"}, Seasons: []string{"winter", "spring", "winter"},
		Occasions: []string{"work", "work"}, Favourite: true, Notes: "n", Size: "M", Brand: "b", Material: "cotton", Pattern: "striped"}
	made := add(t, s, in)
	got, err := s.Item(ctx, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Oxford" || got.Slot != "top" || got.Formality != 3 || !got.Favourite || got.Notes != "n" || got.Size != "M" || got.Brand != "b" || got.Material != "cotton" || got.Pattern != "striped" {
		t.Fatalf("%+v", got)
	}
	if !slices.Equal(got.Colours, []string{"white", "blue"}) || !slices.Equal(got.Seasons, []string{"spring", "winter"}) || !slices.Equal(got.Occasions, []string{"work"}) {
		t.Fatalf("lists: %v %v %v", got.Colours, got.Seasons, got.Occasions)
	}
	if got.CreatedAt.IsZero() || got.RetiredAt != nil || got.PhotoID != nil {
		t.Fatalf("%+v", got)
	}
}

func ids(items []domain.Item) []string {
	out := []string{}
	for _, i := range items {
		out = append(out, i.Name)
	}
	return out
}

func TestFilter(t *testing.T) {
	s, ctx := open(t), context.Background()
	add(t, s, domain.Item{Name: "navy top", Type: "tshirt", Colours: []string{"navy"}})
	add(t, s, domain.Item{Name: "white top", Type: "dress_shirt", Colours: []string{"grey", "white"}})
	add(t, s, domain.Item{Name: "navy jeans", Type: "jeans", Colours: []string{"navy"}})
	add(t, s, domain.Item{Name: "red top", Type: "sweater", Colours: []string{"red"}})
	old := add(t, s, domain.Item{Name: "old top", Type: "tshirt", Colours: []string{"navy"}})
	now := time.Now()
	old.RetiredAt = &now
	if _, err := s.UpdateItem(ctx, old); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		f    ItemFilter
		want []string
	}{
		"all, newest first": {ItemFilter{}, []string{"red top", "navy jeans", "white top", "navy top"}},
		"colour or, slot":   {ItemFilter{Colours: []string{"navy", "white"}, Slots: []string{"top"}}, []string{"white top", "navy top"}},
		"type":              {ItemFilter{Types: []string{"jeans"}}, []string{"navy jeans"}},
		"style":             {ItemFilter{Styles: []string{"smart", "formal"}}, []string{"red top", "white top"}},
		"all-year counts":   {ItemFilter{Seasons: []string{"winter"}}, []string{"red top", "navy jeans", "white top"}},
		"retired":           {ItemFilter{Retired: true}, []string{"old top"}},
		"nothing":           {ItemFilter{Types: []string{"hat"}}, []string{}},
	} {
		got, err := s.Items(ctx, c.f)
		if err != nil || !slices.Equal(ids(got), c.want) {
			t.Errorf("%s: %v %v, want %v", name, ids(got), err, c.want)
		}
	}
}

func TestUpdateReplacesLists(t *testing.T) {
	s, ctx := open(t), context.Background()
	i := add(t, s, domain.Item{Type: "shirt", Colours: []string{"white", "blue"}, Seasons: []string{"winter"}})
	i.Colours, i.Seasons, i.Name = []string{"red"}, []string{}, "New"
	if _, err := s.UpdateItem(ctx, i); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Item(ctx, i.ID)
	if got.Name != "New" || !slices.Equal(got.Colours, []string{"red"}) || len(got.Seasons) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestMissingItem(t *testing.T) {
	s, ctx := open(t), context.Background()
	if _, err := s.Item(ctx, 9); !errors.Is(err, ErrNotFound) {
		t.Errorf("read: %v", err)
	}
	if _, err := s.UpdateItem(ctx, domain.Item{ID: 9, Type: "shirt", Slot: "top", Formality: 3, Pattern: "plain", Name: "x", Colours: []string{"red"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update: %v", err)
	}
	if err := s.DeleteItem(ctx, 9); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
}

func TestDeleteRemovesItsLists(t *testing.T) {
	s, ctx := open(t), context.Background()
	i := add(t, s, domain.Item{Type: "coat", Colours: []string{"grey"}})
	if err := s.DeleteItem(ctx, i.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM item_colour)+(SELECT count(*) FROM item_season)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d left, %v", n, err)
	}
}
