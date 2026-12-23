package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

type Wear struct {
	ID       int64  `json:"id"`
	OutfitID int64  `json:"outfit_id"`
	Date     string `json:"date"` // YYYY-MM-DD
}

// AddWear records that an outfit was worn on a day; once per day.
func (s *Store) AddWear(ctx context.Context, outfit int64, day string) (w Wear, created bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM outfit WHERE id=?`, outfit).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		w, created, err = addWear(ctx, tx, outfit, day)
		return err
	})
	return w, created, err
}

// WearPieces is AddWear for pieces that may not be an outfit yet.
func (s *Store) WearPieces(ctx context.Context, o domain.Outfit, day string) (w Wear, created bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		id, _, err := sameOutfit(ctx, tx, o.Pieces)
		if errors.Is(err, ErrNotFound) {
			o.Saved = false
			id, err = addOutfit(ctx, tx, o)
		}
		if err != nil {
			return err
		}
		w, created, err = addWear(ctx, tx, id, day)
		return err
	})
	return w, created, err
}

func addWear(ctx context.Context, tx *sql.Tx, outfit int64, day string) (Wear, bool, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO wear(outfit_id,day,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, outfit, day, stamp(time.Now()))
	if err != nil {
		return Wear{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Wear{}, false, err
	}
	w := Wear{OutfitID: outfit, Date: day}
	err = tx.QueryRowContext(ctx, `SELECT id FROM wear WHERE outfit_id=? AND day=?`, outfit, day).Scan(&w.ID)
	return w, n > 0, err
}

// Wears lists the latest first; of one item, or of all when item is 0.
func (s *Store) Wears(ctx context.Context, item int64, limit int) ([]Wear, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,outfit_id,day FROM wear
		WHERE ?=0 OR outfit_id IN (SELECT outfit_id FROM outfit_item WHERE item_id=?) ORDER BY day DESC, id DESC LIMIT ?`, item, item, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Wear{}
	for rows.Next() {
		var w Wear
		if err := rows.Scan(&w.ID, &w.OutfitID, &w.Date); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// LastWorn is the last day before day that each item was worn.
func (s *Store) LastWorn(ctx context.Context, day string) (map[int64]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.item_id,max(w.day) FROM wear w JOIN outfit_item p ON p.outfit_id=w.outfit_id WHERE w.day<? GROUP BY p.item_id`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var last string
		if err := rows.Scan(&id, &last); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.DateOnly, last)
		if err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// WornOn are the outfits worn on a day, by their domain.PieceKey.
func (s *Store) WornOn(ctx context.Context, day string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT (SELECT group_concat(item_id ORDER BY item_id) FROM outfit_item WHERE outfit_id=w.outfit_id) FROM wear w WHERE w.day=?`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key sql.NullString
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out[key.String] = true
	}
	return out, rows.Err()
}
