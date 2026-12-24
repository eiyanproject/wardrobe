-- item_id becomes optional: a photo waits here while its item is filled in.
-- SQLite cannot change a column, so the table is copied.
CREATE TABLE photo_new (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id    INTEGER REFERENCES item(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('garment','label','cutout')),
  file       TEXT NOT NULL UNIQUE,
  bytes      INTEGER NOT NULL,
  sha256     TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE (item_id, kind)
) STRICT;
INSERT INTO photo_new SELECT id,item_id,kind,file,bytes,sha256,created_at FROM photo;
-- keep counting where the old table was: a used id must not come back
DELETE FROM sqlite_sequence WHERE name='photo_new';
INSERT INTO sqlite_sequence(name,seq) SELECT 'photo_new',seq FROM sqlite_sequence WHERE name='photo';
DROP TABLE photo;
ALTER TABLE photo_new RENAME TO photo;

CREATE TABLE tag_job (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  photo_id    INTEGER NOT NULL REFERENCES photo(id) ON DELETE CASCADE,
  kind        TEXT NOT NULL CHECK (kind IN ('tag','cutout')),
  state       TEXT NOT NULL CHECK (state IN ('queued','running','done','failed')),
  attempts    INTEGER NOT NULL DEFAULT 0,
  result      TEXT NOT NULL DEFAULT '', -- JSON
  error       TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  finished_at TEXT,
  UNIQUE (photo_id, kind)
) STRICT;
CREATE INDEX tag_job_state ON tag_job(state);
