-- saved 0: made by wearing pieces that were never saved as an outfit, or
-- deleted from the list after it was worn. It only carries the history.
CREATE TABLE outfit (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  source     TEXT NOT NULL CHECK (source IN ('suggested','picked')),
  saved      INTEGER NOT NULL CHECK (saved IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;

-- x, y: centre as a share of the canvas. NULL: the usual place of the slot.
CREATE TABLE outfit_item (
  outfit_id INTEGER NOT NULL REFERENCES outfit(id) ON DELETE CASCADE,
  item_id   INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  slot      TEXT NOT NULL,
  x         REAL CHECK (x BETWEEN 0 AND 1),
  y         REAL CHECK (y BETWEEN 0 AND 1),
  scale     REAL CHECK (scale BETWEEN 0.25 AND 3),
  layer     INTEGER CHECK (layer BETWEEN 0 AND 20),
  PRIMARY KEY (outfit_id, slot),
  UNIQUE (outfit_id, item_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX outfit_item_item ON outfit_item(item_id);

CREATE TABLE wear (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  outfit_id  INTEGER NOT NULL REFERENCES outfit(id) ON DELETE CASCADE,
  day        TEXT NOT NULL CHECK (day GLOB '????-??-??'),
  created_at TEXT NOT NULL,
  UNIQUE (outfit_id, day)
) STRICT;
