package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

// ItemFilter: values within a field are alternatives, fields add up.
type ItemFilter struct {
	Types, Colours, Seasons, Styles, Slots []string
	Retired                                bool // only retired items, instead of only current ones
}

// CreateItem fills in what the type implies and stores the item.
func (s *Store) CreateItem(ctx context.Context, i domain.Item) (domain.Item, error) {
	return s.CreateItemOnce(ctx, i, "")
}

// CreateItemOnce also stores the key of the form it came from; see ItemOfForm.
func (s *Store) CreateItemOnce(ctx context.Context, i domain.Item, key string) (domain.Item, error) {
	form := sql.NullString{String: key, Valid: key != ""}
	i = i.Fill()
	now := stamp(time.Now())
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO item(name,type,slot,formality,pattern,favourite,notes,size,brand,material,plain_photo,retired_at,created_at,updated_at,form_key)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			i.Name, i.Type, i.Slot, i.Formality, i.Pattern, i.Favourite, i.Notes, i.Size, i.Brand, i.Material, i.PlainPhoto, stampOrNil(i.RetiredAt), now, now, form)
		if err != nil {
			return err
		}
		if i.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return addLists(ctx, tx, i)
	})
	if err != nil {
		return domain.Item{}, err
	}
	return s.Item(ctx, i.ID)
}

// ItemOfForm is the item an earlier sending of the same form made.
func (s *Store) ItemOfForm(ctx context.Context, key string) (domain.Item, error) {
	items, err := s.queryItems(ctx, `i.form_key=?`, key)
	if err == nil && len(items) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return domain.Item{}, err
	}
	return items[0], nil
}

func (s *Store) UpdateItem(ctx context.Context, i domain.Item) (domain.Item, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE item SET name=?,type=?,slot=?,formality=?,pattern=?,favourite=?,notes=?,size=?,brand=?,material=?,plain_photo=?,retired_at=?,updated_at=? WHERE id=?`,
			i.Name, i.Type, i.Slot, i.Formality, i.Pattern, i.Favourite, i.Notes, i.Size, i.Brand, i.Material, i.PlainPhoto, stampOrNil(i.RetiredAt), stamp(time.Now()), i.ID)
		if err := oneRow(res, err); err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM item_colour WHERE item_id=?`,
			`DELETE FROM item_season WHERE item_id=?`,
			`DELETE FROM item_occasion WHERE item_id=?`,
		} {
			if _, err := tx.ExecContext(ctx, q, i.ID); err != nil {
				return err
			}
		}
		return addLists(ctx, tx, i)
	})
	if err != nil {
		return domain.Item{}, err
	}
	return s.Item(ctx, i.ID)
}

// DeleteItem also takes the item out of its outfits, and removes an outfit that
// has nothing left.
func (s *Store) DeleteItem(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM item WHERE id=?`, id)
		if err := oneRow(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM outfit WHERE NOT EXISTS (SELECT 1 FROM outfit_item WHERE outfit_id=outfit.id)`)
		return err
	})
}

func (s *Store) Item(ctx context.Context, id int64) (domain.Item, error) {
	items, err := s.queryItems(ctx, `i.id=?`, id)
	if err != nil {
		return domain.Item{}, err
	}
	if len(items) == 0 {
		return domain.Item{}, ErrNotFound
	}
	return items[0], nil
}

// Items lists the newest first.
func (s *Store) Items(ctx context.Context, f ItemFilter) ([]domain.Item, error) {
	where := []string{"i.retired_at IS NULL"}
	if f.Retired {
		where[0] = "i.retired_at IS NOT NULL"
	}
	var args []any
	in := func(clause string, values []string) {
		if len(values) == 0 {
			return
		}
		where = append(where, strings.Replace(clause, "(?)", "(?"+strings.Repeat(",?", len(values)-1)+")", 1))
		for _, v := range values {
			args = append(args, v)
		}
	}
	in(`i.type IN (?)`, f.Types)
	in(`i.slot IN (?)`, f.Slots)
	in(`EXISTS (SELECT 1 FROM item_colour c WHERE c.item_id=i.id AND c.colour IN (?))`, f.Colours)
	in(`(NOT EXISTS (SELECT 1 FROM item_season a WHERE a.item_id=i.id)
		OR EXISTS (SELECT 1 FROM item_season b WHERE b.item_id=i.id AND b.season IN (?)))`, f.Seasons)
	if len(f.Styles) > 0 {
		var any []string
		for _, id := range f.Styles {
			if st, ok := domain.StyleByID(id); ok {
				any = append(any, `i.formality BETWEEN ? AND ?`)
				args = append(args, st.Min, st.Max)
			}
		}
		if any == nil {
			any = []string{"0"}
		}
		where = append(where, "("+strings.Join(any, " OR ")+")")
	}
	return s.queryItems(ctx, strings.Join(where, " AND "), args...)
}

// queryItems reads items with their lists. where is built from the constant
// pieces above; every value is an argument.
func (s *Store) queryItems(ctx context.Context, where string, args ...any) ([]domain.Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id,i.name,i.type,i.slot,i.formality,i.pattern,i.favourite,i.notes,i.size,i.brand,i.material,i.plain_photo,i.retired_at,i.created_at,i.updated_at,
		(SELECT group_concat(colour ORDER BY rank) FROM item_colour WHERE item_id=i.id),
		(SELECT group_concat(season) FROM item_season WHERE item_id=i.id),
		(SELECT group_concat(occasion) FROM item_occasion WHERE item_id=i.id),
		(SELECT id FROM photo WHERE item_id=i.id AND kind='garment'),
		(SELECT id FROM photo WHERE item_id=i.id AND kind='cutout')
		FROM item i WHERE `+where+` ORDER BY i.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Item{}
	for rows.Next() {
		var i domain.Item
		var retired, colours, seasons, occasions sql.NullString
		var created, updated string
		if err := rows.Scan(&i.ID, &i.Name, &i.Type, &i.Slot, &i.Formality, &i.Pattern, &i.Favourite, &i.Notes, &i.Size, &i.Brand, &i.Material, &i.PlainPhoto,
			&retired, &created, &updated, &colours, &seasons, &occasions, &i.PhotoID, &i.CutoutID); err != nil {
			return nil, err
		}
		if retired.Valid {
			t := parseStamp(retired.String)
			i.RetiredAt = &t
		}
		i.CreatedAt, i.UpdatedAt = parseStamp(created), parseStamp(updated)
		i.Colours = split(colours.String)
		i.Seasons = inOrder(split(seasons.String), domain.Seasons)
		i.Occasions = inOrder(split(occasions.String), domain.Occasions)
		out = append(out, i)
	}
	return out, rows.Err()
}

func addLists(ctx context.Context, tx *sql.Tx, i domain.Item) error {
	for n, c := range i.Colours {
		if _, err := tx.ExecContext(ctx, `INSERT INTO item_colour(item_id,rank,colour) VALUES(?,?,?)`, i.ID, n+1, c); err != nil {
			return err
		}
	}
	for _, v := range i.Seasons {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_season(item_id,season) VALUES(?,?)`, i.ID, v); err != nil {
			return err
		}
	}
	for _, v := range i.Occasions {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_occasion(item_id,occasion) VALUES(?,?)`, i.ID, v); err != nil {
			return err
		}
	}
	return nil
}

func split(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

// inOrder sorts have the way the fixed list all is written.
func inOrder(have, all []string) []string {
	set := map[string]bool{}
	for _, v := range have {
		set[v] = true
	}
	out := []string{}
	for _, v := range all {
		if set[v] {
			out = append(out, v)
		}
	}
	return out
}

func stampOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return stamp(*t)
}

// oneRow turns "nothing matched" into ErrNotFound.
func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return ErrNotFound
	}
	return nil
}
