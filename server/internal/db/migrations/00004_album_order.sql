-- +goose Up
-- 'date' = by capture time (default); 'custom' = the order the user arranged (album_items.position).
ALTER TABLE albums ADD COLUMN sort_mode text NOT NULL DEFAULT 'date' CHECK (sort_mode IN ('date', 'custom'));
CREATE INDEX album_items_position_idx ON album_items(album_id, position);

-- +goose Down
DROP INDEX album_items_position_idx;
ALTER TABLE albums DROP COLUMN sort_mode;
