-- file is a generated name; the thumbnail is the same name with "_t" added.
-- AUTOINCREMENT: an id is never used again, so browsers may keep photos.
CREATE TABLE photo (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id    INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('garment','label','cutout')),
  file       TEXT NOT NULL UNIQUE,
  bytes      INTEGER NOT NULL,
  sha256     TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE (item_id, kind)
) STRICT;
