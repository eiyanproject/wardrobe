-- The person prefers the plain photo over its cut-out on the canvas.
ALTER TABLE item ADD COLUMN plain_photo INTEGER NOT NULL DEFAULT 0;
