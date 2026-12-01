-- +goose Up
-- Number of photos in this item's duplicate group (1 = no duplicates).
ALTER TABLE source_items ADD COLUMN dup_count int NOT NULL DEFAULT 1;
CREATE INDEX source_items_moment_idx ON source_items(moment_id);
CREATE INDEX favorites_file_idx ON favorites(file_id);

-- +goose Down
DROP INDEX favorites_file_idx;
DROP INDEX source_items_moment_idx;
ALTER TABLE source_items DROP COLUMN dup_count;
