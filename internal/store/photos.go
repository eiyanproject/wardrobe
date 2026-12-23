package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Photo struct {
	ID     int64  `json:"id"`
	ItemID int64  `json:"item_id"`
	Kind   string `json:"kind"`
	File   string `json:"-"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"-"`
}

const photoColumns = `SELECT id,item_id,kind,file,bytes,sha256 FROM photo `

func scanPhoto(row interface{ Scan(...any) error }) (Photo, error) {
	var p Photo
	err := row.Scan(&p.ID, &p.ItemID, &p.Kind, &p.File, &p.Bytes, &p.SHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// AddPhoto stores the photo in place of the item's earlier one of that kind,
// and returns the file name of that one, or "".
func (s *Store) AddPhoto(ctx context.Context, p Photo) (added Photo, replaced string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE id=?`, p.ItemID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		old, err := scanPhoto(tx.QueryRowContext(ctx, photoColumns+`WHERE item_id=? AND kind=?`, p.ItemID, p.Kind))
		if err == nil {
			replaced = old.File
			_, err = tx.ExecContext(ctx, `DELETE FROM photo WHERE id=?`, old.ID)
		} else if errors.Is(err, ErrNotFound) {
			err = nil
		}
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO photo(item_id,kind,file,bytes,sha256,created_at) VALUES(?,?,?,?,?,?)`,
			p.ItemID, p.Kind, p.File, p.Bytes, p.SHA256, stamp(time.Now()))
		if err != nil {
			return err
		}
		p.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Photo{}, "", err
	}
	return p, replaced, nil
}

func (s *Store) Photo(ctx context.Context, id int64) (Photo, error) {
	return scanPhoto(s.db.QueryRowContext(ctx, photoColumns+`WHERE id=?`, id))
}

// PhotoFiles are the file names of one item, or of every item when item is 0.
func (s *Store) PhotoFiles(ctx context.Context, item int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT file FROM photo WHERE ?=0 OR item_id=?`, item, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CountItems(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE retired_at IS NULL`).Scan(&n)
	return n, err
}
