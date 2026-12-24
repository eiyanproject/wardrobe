package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Photo struct {
	ID     int64  `json:"id"`
	ItemID int64  `json:"item_id,omitempty"` // 0: waits for its item
	Kind   string `json:"kind"`
	File   string `json:"-"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"-"`
}

const photoColumns = `SELECT id,coalesce(item_id,0),kind,file,bytes,sha256 FROM photo `

func scanPhoto(row interface{ Scan(...any) error }) (Photo, error) {
	var p Photo
	err := row.Scan(&p.ID, &p.ItemID, &p.Kind, &p.File, &p.Bytes, &p.SHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// AddPhoto stores the photo in place of the item's earlier one of that kind,
// and returns the file name of that one, or "". Without an item it waits for one.
func (s *Store) AddPhoto(ctx context.Context, p Photo) (added Photo, replaced string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) (err error) {
		var item any
		if p.ItemID != 0 {
			item = p.ItemID
			if replaced, err = clearPlace(ctx, tx, p.ItemID, p.Kind); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO photo(item_id,kind,file,bytes,sha256,created_at) VALUES(?,?,?,?,?,?)`,
			item, p.Kind, p.File, p.Bytes, p.SHA256, stamp(time.Now()))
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

// clearPlace makes room for an item's new photo: it deletes the row of the
// earlier one of that kind and returns its file name, or "".
func clearPlace(ctx context.Context, tx *sql.Tx, item int64, kind string) (string, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE id=?`, item).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", ErrNotFound
	}
	old, err := scanPhoto(tx.QueryRowContext(ctx, photoColumns+`WHERE item_id=? AND kind=?`, item, kind))
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM photo WHERE id=?`, old.ID)
	return old.File, err
}

// GivePhoto gives a waiting photo to an item. A photo the item already has is
// fine; one of another item is ErrNotFound.
func (s *Store) GivePhoto(ctx context.Context, photo, item int64) (replaced string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		p, err := scanPhoto(tx.QueryRowContext(ctx, photoColumns+`WHERE id=?`, photo))
		if err != nil {
			return err
		}
		if p.ItemID == item {
			return nil
		}
		if p.ItemID != 0 {
			return ErrNotFound
		}
		if replaced, err = clearPlace(ctx, tx, item, p.Kind); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE photo SET item_id=? WHERE id=?`, item, photo)
		return err
	})
	return replaced, err
}

// WaitingPhotos have no item yet, the newest first.
func (s *Store) WaitingPhotos(ctx context.Context) ([]Photo, error) {
	rows, err := s.db.QueryContext(ctx, photoColumns+`WHERE item_id IS NULL ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Photo{}
	for rows.Next() {
		p, err := scanPhoto(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteWaitingPhoto deletes the row of a photo that has no item, and returns
// its file name.
func (s *Store) DeleteWaitingPhoto(ctx context.Context, id int64) (string, error) {
	files, err := s.deleteWaiting(ctx, `id=?`, id)
	if err == nil && len(files) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return files[0], nil
}

// DeletePhotosWaitingSince does so for all that came before t.
func (s *Store) DeletePhotosWaitingSince(ctx context.Context, t time.Time) ([]string, error) {
	return s.deleteWaiting(ctx, `created_at<?`, stamp(t))
}

func (s *Store) deleteWaiting(ctx context.Context, where string, arg any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM photo WHERE item_id IS NULL AND `+where+` RETURNING file`, arg)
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
