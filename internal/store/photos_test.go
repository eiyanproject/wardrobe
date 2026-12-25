package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// A database from before photos could wait, whose newest photo was deleted.
func TestUpgradeKeepsPhotosAndNeverReusesAnID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := migrations.ReadDir("migrations")
	for _, f := range files[:4] {
		b, _ := migrations.ReadFile("migrations/" + f.Name())
		if _, err := db.Exec(string(b)); err != nil {
			t.Fatal(f.Name(), err)
		}
	}
	if _, err := db.Exec(`PRAGMA user_version=4;
		INSERT INTO item(name,type,slot,formality,created_at,updated_at) VALUES('Coat','coat','outerwear',4,'','');
		INSERT INTO photo(item_id,kind,file,bytes,sha256,created_at) VALUES(1,'garment','a.jpg',1,'',''),(1,'label','b.jpg',1,'','');
		DELETE FROM photo WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if p, err := s.Photo(ctx, 1); err != nil || p.File != "a.jpg" || p.ItemID != 1 {
		t.Errorf("%+v %v", p, err)
	}
	p, _, err := s.AddPhoto(ctx, Photo{Kind: "garment", File: "c.jpg"})
	if err != nil || p.ID != 3 {
		t.Errorf("the new photo has id %d, %v", p.ID, err)
	}
	if err := s.DeleteItem(ctx, 1); err != nil {
		t.Error(err)
	}
	if _, err := s.Photo(ctx, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("the photo outlived its item: %v", err)
	}
}

func TestWaitingPhotos(t *testing.T) {
	s, ctx := open(t), context.Background()
	add := func(p Photo) int64 {
		t.Helper()
		p, _, err := s.AddPhoto(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	i, err := s.CreateItem(ctx, domain.Item{Type: "coat", Colours: []string{"grey"}})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.CreateItem(ctx, domain.Item{Type: "coat", Colours: []string{"grey"}})
	old := add(Photo{ItemID: i.ID, Kind: "garment", File: "old.jpg"})
	a, b := add(Photo{Kind: "garment", File: "a.jpg"}), add(Photo{Kind: "garment", File: "b.jpg"})

	if w, err := s.WaitingPhotos(ctx); err != nil || len(w) != 2 || w[0].ID != b {
		t.Errorf("%+v %v", w, err)
	}
	if gone, err := s.GivePhoto(ctx, a, i.ID); err != nil || len(gone) != 1 || gone[0] != "old.jpg" {
		t.Errorf("%q %v", gone, err)
	}
	if _, err := s.Photo(ctx, old); !errors.Is(err, ErrNotFound) {
		t.Error("the replaced photo is still there")
	}
	if gone, err := s.GivePhoto(ctx, a, i.ID); err != nil || len(gone) != 0 {
		t.Errorf("giving it twice: %q %v", gone, err)
	}
	if _, err := s.GivePhoto(ctx, a, other.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("taken from another item: %v", err)
	}
	if _, err := s.DeleteWaitingPhoto(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted the photo of an item: %v", err)
	}
	if f, err := s.DeleteWaitingPhoto(ctx, b); err != nil || f != "b.jpg" {
		t.Errorf("%q %v", f, err)
	}
}
