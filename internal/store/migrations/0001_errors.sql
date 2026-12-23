-- The newest 500 errors, for the Status screen and /api/v1/debug/errors.
CREATE TABLE error_log (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         TEXT NOT NULL,
  kind       TEXT NOT NULL,
  message    TEXT NOT NULL,
  stack      TEXT NOT NULL DEFAULT '',
  route      TEXT NOT NULL DEFAULT '',
  request_id TEXT NOT NULL DEFAULT '',
  version    TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX error_log_request ON error_log(request_id);
