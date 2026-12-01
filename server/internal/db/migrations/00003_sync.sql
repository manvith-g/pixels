-- +goose Up
-- What a refresh found: photos new since the run started, and photos gone from Drive.
ALTER TABLE import_runs ADD COLUMN added int NOT NULL DEFAULT 0;
ALTER TABLE import_runs ADD COLUMN removed int NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE import_runs DROP COLUMN removed;
ALTER TABLE import_runs DROP COLUMN added;
