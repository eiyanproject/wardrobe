-- The person prefers the plain photo over its cut-out on the canvas.
ALTER TABLE item ADD COLUMN plain_photo INTEGER NOT NULL DEFAULT 0;
-- Made up by the form that creates the item, so that sending it again after a
-- lost answer does not make a second one.
ALTER TABLE item ADD COLUMN form_key TEXT;
CREATE UNIQUE INDEX item_form_key ON item(form_key);
