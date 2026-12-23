package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// Outfits lists the saved ones, the newest first.
func (s *Store) Outfits(ctx context.Context) ([]domain.Outfit, error) {
	return s.queryOutfits(ctx, `o.saved=1`)
}

func (s *Store) Outfit(ctx context.Context, id int64) (domain.Outfit, error) {
	os, err := s.queryOutfits(ctx, `o.id=?`, id)
	if err != nil {
		return domain.Outfit{}, err
	}
	if len(os) == 0 {
		return domain.Outfit{}, ErrNotFound
	}
	return os[0], nil
}

// ItemsByID finds items, also retired ones; an unknown id is left out.
func (s *Store) ItemsByID(ctx context.Context, ids []int64) (map[int64]domain.Item, error) {
	out := map[int64]domain.Item{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for n, id := range ids {
		args[n] = id
	}
	items, err := s.queryItems(ctx, `i.id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...)
	for _, i := range items {
		out[i.ID] = i
	}
	return out, err
}

// queryOutfits reads outfits with their pieces. where is a constant; every
// value is an argument.
func (s *Store) queryOutfits(ctx context.Context, where string, args ...any) ([]domain.Outfit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,o.name,o.source,o.saved,coalesce((SELECT max(day) FROM wear WHERE outfit_id=o.id),''),
		p.item_id,p.slot,p.x,p.y,p.scale,p.layer
		FROM outfit o JOIN outfit_item p ON p.outfit_id=o.id WHERE `+where+` ORDER BY o.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Outfit{}
	var ids []int64
	for rows.Next() {
		var o domain.Outfit
		var p domain.Piece
		if err := rows.Scan(&o.ID, &o.Name, &o.Source, &o.Saved, &o.LastWorn, &p.ItemID, &p.Slot, &p.X, &p.Y, &p.Scale, &p.Layer); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != o.ID {
			out = append(out, o)
		}
		last := &out[len(out)-1]
		last.Pieces = append(last.Pieces, p)
		if !slices.Contains(ids, p.ItemID) {
			ids = append(ids, p.ItemID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items, err := s.ItemsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, o := range out {
		domain.SortPieces(o.Pieces)
		for n := range o.Pieces {
			if i, ok := items[o.Pieces[n].ItemID]; ok {
				o.Pieces[n].Item = &i
			}
		}
	}
	return out, nil
}

// SaveOutfit stores an outfit. The same pieces are the same outfit: saving
// them again keeps one, with the later arrangement and, if given, name.
func (s *Store) SaveOutfit(ctx context.Context, o domain.Outfit, unnamed string) (saved domain.Outfit, created bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		id, was, err := sameOutfit(ctx, tx, o.Pieces)
		if errors.Is(err, ErrNotFound) {
			created = true
			if o.Name == "" {
				o.Name = unnamed
			}
			o.Saved = true
			o.ID, err = addOutfit(ctx, tx, o)
			return err
		}
		if err != nil {
			return err
		}
		o.ID, created = id, !was
		if _, err := tx.ExecContext(ctx, `UPDATE outfit SET saved=1, name=CASE WHEN ?='' THEN name ELSE ? END, updated_at=? WHERE id=?`,
			o.Name, o.Name, stamp(time.Now()), id); err != nil {
			return err
		}
		if !slices.ContainsFunc(o.Pieces, placed) {
			return nil // nothing said about places: keep how it was arranged
		}
		return setPieces(ctx, tx, id, o.Pieces)
	})
	if err != nil {
		return domain.Outfit{}, false, err
	}
	saved, err = s.Outfit(ctx, o.ID)
	return saved, created, err
}

// UpdateOutfit changes what is not nil. An outfit that was worn and now gets
// other pieces leaves its history behind with the pieces that were worn.
func (s *Store) UpdateOutfit(ctx context.Context, id int64, name *string, pieces []domain.Piece) (domain.Outfit, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE outfit SET saved=1, name=coalesce(?,name), updated_at=? WHERE id=?`, name, stamp(time.Now()), id)
		if err := oneRow(res, err); err != nil || pieces == nil {
			return err
		}
		var had string
		var wears int
		if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT group_concat(item_id ORDER BY item_id) FROM outfit_item WHERE outfit_id=?),''),
			(SELECT count(*) FROM wear WHERE outfit_id=?)`, id, id).Scan(&had, &wears); err != nil {
			return err
		}
		if wears > 0 && had != domain.PieceKey(pieces) {
			if err := leaveHistory(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := setPieces(ctx, tx, id, pieces); err != nil {
			return err
		}
		return joinHistory(ctx, tx, id, domain.PieceKey(pieces))
	})
	if err != nil {
		return domain.Outfit{}, err
	}
	return s.Outfit(ctx, id)
}

func placed(p domain.Piece) bool { return p.X != nil || p.Y != nil || p.Scale != nil || p.Layer != nil }

// joinHistory brings the wears of these same pieces, kept on unsaved outfits,
// to the outfit that has them now. A day that both have counts once.
func joinHistory(ctx context.Context, tx *sql.Tx, id int64, key string) error {
	const twins = `SELECT o.id FROM outfit o WHERE o.saved=0 AND o.id<>? AND (SELECT group_concat(item_id ORDER BY item_id) FROM outfit_item WHERE outfit_id=o.id)=?`
	if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE wear SET outfit_id=? WHERE outfit_id IN (`+twins+`)`, id, id, key); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM outfit WHERE id IN (`+twins+`)`, id, key)
	return err
}

// leaveHistory moves the wears of an outfit to an unsaved copy of it.
func leaveHistory(ctx context.Context, tx *sql.Tx, id int64) error {
	now := stamp(time.Now())
	res, err := tx.ExecContext(ctx, `INSERT INTO outfit(name,source,saved,created_at,updated_at) SELECT name,source,0,created_at,? FROM outfit WHERE id=?`, now, id)
	if err != nil {
		return err
	}
	twin, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO outfit_item(outfit_id,item_id,slot,x,y,scale,layer) SELECT ?,item_id,slot,x,y,scale,layer FROM outfit_item WHERE outfit_id=?`, twin, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE wear SET outfit_id=? WHERE outfit_id=?`, twin, id)
	return err
}

// DeleteOutfit takes it off the list. One that was worn stays as history.
func (s *Store) DeleteOutfit(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE outfit SET saved=0 WHERE id=? AND saved=1`, id)
		if err := oneRow(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM outfit WHERE id=? AND NOT EXISTS (SELECT 1 FROM wear WHERE outfit_id=outfit.id)`, id)
		return err
	})
}

// sameOutfit finds the outfit with exactly these pieces, a saved one first.
func sameOutfit(ctx context.Context, tx *sql.Tx, pieces []domain.Piece) (id int64, saved bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT o.id,o.saved FROM outfit o WHERE
		(SELECT group_concat(item_id ORDER BY item_id) FROM outfit_item WHERE outfit_id=o.id)=?
		ORDER BY o.saved DESC, o.id LIMIT 1`, domain.PieceKey(pieces)).Scan(&id, &saved)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, saved, err
}

func addOutfit(ctx context.Context, tx *sql.Tx, o domain.Outfit) (int64, error) {
	now := stamp(time.Now())
	res, err := tx.ExecContext(ctx, `INSERT INTO outfit(name,source,saved,created_at,updated_at) VALUES(?,?,?,?,?)`, o.Name, o.Source, o.Saved, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, setPieces(ctx, tx, id, o.Pieces)
}

func setPieces(ctx context.Context, tx *sql.Tx, id int64, pieces []domain.Piece) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM outfit_item WHERE outfit_id=?`, id); err != nil {
		return err
	}
	for _, p := range pieces {
		if _, err := tx.ExecContext(ctx, `INSERT INTO outfit_item(outfit_id,item_id,slot,x,y,scale,layer) VALUES(?,?,?,?,?,?,?)`,
			id, p.ItemID, p.Slot, p.X, p.Y, p.Scale, p.Layer); err != nil {
			return err
		}
	}
	return nil
}

// SavedKeys are the saved outfits, by their domain.PieceKey.
func (s *Store) SavedKeys(ctx context.Context) (map[string]bool, error) {
	return s.keys(ctx, `SELECT group_concat(p.item_id ORDER BY p.item_id) FROM outfit_item p JOIN outfit o ON o.id=p.outfit_id WHERE o.saved=1 GROUP BY o.id`)
}

func (s *Store) keys(ctx context.Context, query string, args ...any) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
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
