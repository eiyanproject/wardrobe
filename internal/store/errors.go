package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type ErrorRow struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Stack     string    `json:"stack"`
	Route     string    `json:"route"`
	RequestID string    `json:"request_id"`
	Version   string    `json:"version"`
}

const keepErrors = 500

const timeFormat = "2006-01-02T15:04:05.000Z"

func stamp(t time.Time) string { return t.UTC().Format(timeFormat) }

func parseStamp(s string) time.Time {
	t, _ := time.Parse(timeFormat, s)
	return t
}

func (s *Store) AddError(ctx context.Context, e ErrorRow) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO error_log(at,kind,message,stack,route,request_id,version) VALUES(?,?,?,?,?,?,?)`,
			stamp(e.At), e.Kind, e.Message, e.Stack, e.Route, e.RequestID, e.Version)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM error_log WHERE id <= (SELECT max(id) FROM error_log) - ?`, keepErrors)
		return err
	})
}

const errorColumns = `SELECT id,at,kind,message,stack,route,request_id,version FROM error_log `

func scanError(row interface{ Scan(...any) error }) (ErrorRow, error) {
	var e ErrorRow
	var at string
	err := row.Scan(&e.ID, &at, &e.Kind, &e.Message, &e.Stack, &e.Route, &e.RequestID, &e.Version)
	e.At = parseStamp(at)
	return e, err
}

// Errors lists the newest first.
func (s *Store) Errors(ctx context.Context, limit int) ([]ErrorRow, error) {
	rows, err := s.db.QueryContext(ctx, errorColumns+`ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ErrorRow{}
	for rows.Next() {
		e, err := scanError(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ErrorByRequest(ctx context.Context, id string) (ErrorRow, error) {
	e, err := scanError(s.db.QueryRowContext(ctx, errorColumns+`WHERE request_id=? ORDER BY id DESC LIMIT 1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (s *Store) ErrorsSince(ctx context.Context, t time.Time) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM error_log WHERE at >= ?`, stamp(t)).Scan(&n)
	return n, err
}
