CREATE TABLE item (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL CHECK (name <> ''),
  type       TEXT NOT NULL CHECK (type <> ''),
  slot       TEXT NOT NULL CHECK (slot IN ('top','bottom','onepiece','outerwear','shoes','belt','bag','hat','tie','scarf')),
  formality  INTEGER NOT NULL CHECK (formality BETWEEN 1 AND 5),
  pattern    TEXT NOT NULL DEFAULT 'plain',
  favourite  INTEGER NOT NULL DEFAULT 0 CHECK (favourite IN (0,1)),
  notes      TEXT NOT NULL DEFAULT '',
  size       TEXT NOT NULL DEFAULT '',
  brand      TEXT NOT NULL DEFAULT '',
  material   TEXT NOT NULL DEFAULT '',
  retired_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;

-- rank 1 is the main colour
CREATE TABLE item_colour (
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  rank    INTEGER NOT NULL CHECK (rank BETWEEN 1 AND 3),
  colour  TEXT NOT NULL,
  PRIMARY KEY (item_id, rank),
  UNIQUE (item_id, colour)
) STRICT, WITHOUT ROWID;

-- no rows: all year
CREATE TABLE item_season (
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  season  TEXT NOT NULL CHECK (season IN ('spring','summer','autumn','winter')),
  PRIMARY KEY (item_id, season)
) STRICT, WITHOUT ROWID;

-- no rows: any occasion
CREATE TABLE item_occasion (
  item_id  INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  occasion TEXT NOT NULL,
  PRIMARY KEY (item_id, occasion)
) STRICT, WITHOUT ROWID;
