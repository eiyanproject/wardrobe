package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

func withPhoto(t *testing.T, s *Store, file string) (domain.Item, Photo) {
	t.Helper()
	i, err := s.CreateItem(context.Background(), domain.Item{Type: "coat", Colours: []string{"navy"}}.Fill())
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := s.AddPhoto(context.Background(), Photo{ItemID: i.ID, Kind: "garment", File: file})
	if err != nil {
		t.Fatal(err)
	}
	return i, p
}

func TestCutoutGoesWithItsPhoto(t *testing.T) {
	s, ctx := open(t), context.Background()
	i, p := withPhoto(t, s, "a.jpg")
	if old, err := s.AddCutout(ctx, p.ID, Photo{File: "a.webp", Bytes: 5}); err != nil || len(old) != 0 {
		t.Fatalf("%v %v", old, err)
	}
	i, _ = s.Item(ctx, i.ID)
	if i.CutoutID == nil || i.PhotoID == nil || *i.PhotoID != p.ID {
		t.Fatalf("%+v", i)
	}
	i.PlainPhoto = true
	if i, _ = s.UpdateItem(ctx, i); !i.PlainPhoto {
		t.Error("the choice for the plain photo was not kept")
	}
	_, gone, err := s.AddPhoto(ctx, Photo{ItemID: i.ID, Kind: "garment", File: "b.jpg"})
	slices.Sort(gone)
	if err != nil || !slices.Equal(gone, []string{"a.jpg", "a.webp"}) {
		t.Errorf("%v %v", gone, err)
	}
	if i, _ = s.Item(ctx, i.ID); i.CutoutID != nil || i.PlainPhoto {
		t.Errorf("a new photo gets a new try: %+v", i)
	}
	// The work on the first photo ends only now.
	if _, err := s.AddCutout(ctx, p.ID, Photo{File: "late.webp"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	if _, _, err := s.AddPhoto(ctx, Photo{ItemID: i.ID, Kind: "label", File: "l.jpg"}); err != nil {
		t.Fatal(err)
	}
}

func TestCutoutsComeAfterTags(t *testing.T) {
	s, ctx := open(t), context.Background()
	_, a := withPhoto(t, s, "a.jpg")
	_, b := withPhoto(t, s, "b.jpg")
	if _, err := s.AddCutout(ctx, b.ID, Photo{File: "b.webp"}); err != nil {
		t.Fatal(err)
	}
	w, _, err := s.AddPhoto(ctx, Photo{Kind: "garment", File: "w.jpg"}) // waits for its item
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // asking twice makes one job
		if err := s.QueueCutouts(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.QueueTagJob(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	first, _ := s.NextTagJob(ctx)
	first.State, first.Attempts = "queued", 2 // a tag that failed still goes first
	if err := s.EndTagJob(ctx, first); err != nil {
		t.Fatal(err)
	}
	again, _ := s.NextTagJob(ctx)
	if first.Kind != "tag" || again.ID != first.ID {
		t.Errorf("%+v %+v", first, again)
	}
	second, err := s.NextTagJob(ctx)
	if err != nil || second.Kind != "cutout" || second.PhotoID != a.ID {
		t.Errorf("%+v %v", second, err)
	}
	if j, err := s.NextTagJob(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("%+v %v", j, err)
	}
}
