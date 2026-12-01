-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector; -- reserved for Phase 2 (faces, semantic search)

-- ---------- users & auth ----------
CREATE TABLE users (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email       text UNIQUE,                 -- NULL for guests
    name        text NOT NULL DEFAULT '',
    avatar_url  text NOT NULL DEFAULT '',
    is_guest    boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE google_credentials (
    user_id            uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    google_sub         text NOT NULL UNIQUE,
    refresh_token_enc  bytea,                -- AES-GCM encrypted
    scopes             text[] NOT NULL DEFAULT '{}',
    updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id_hash     bytea PRIMARY KEY,           -- sha256 of the cookie value
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions(user_id);

-- ---------- Drive files (shared across users, processed once) ----------
CREATE TABLE drive_files (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    drive_file_id      text NOT NULL UNIQUE,
    name               text NOT NULL,
    mime_type          text NOT NULL,
    size_bytes         bigint,
    md5                text,
    width              int,
    height             int,
    rotation           int NOT NULL DEFAULT 0,
    taken_at           timestamptz,
    taken_at_source    text NOT NULL DEFAULT 'unknown', -- exif | filename | drive_created | unknown
    camera_make        text,
    camera_model       text,
    lat                double precision,
    lng                double precision,
    duration_ms        bigint,
    drive_created_at   timestamptz,
    drive_modified_at  timestamptz,
    owner_name         text,
    thumb_status       text NOT NULL DEFAULT 'pending', -- pending | done | failed
    grid_key           text,
    preview_key        text,
    blurhash           text,
    phash              bigint,
    is_clutter         boolean NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX drive_files_taken_idx ON drive_files(taken_at, id);
CREATE INDEX drive_files_md5_idx ON drive_files(md5) WHERE md5 IS NOT NULL;

-- ---------- sources (a user's saved folder link) ----------
CREATE TABLE sources (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    drive_folder_id  text NOT NULL,
    resource_key     text,
    original_link    text NOT NULL,
    title            text NOT NULL,
    access_mode      text NOT NULL CHECK (access_mode IN ('public', 'oauth')),
    status           text NOT NULL DEFAULT 'pending', -- pending | importing | ready | error | no_access
    item_count       int NOT NULL DEFAULT 0,
    last_synced_at   timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, drive_folder_id)
);

CREATE TABLE source_folders (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id        uuid NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    drive_folder_id  text NOT NULL,
    path             text NOT NULL,          -- e.g. "Day 2/Priya's phone"; '' for root
    UNIQUE (source_id, drive_folder_id)
);

CREATE TABLE moments (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id   uuid NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    starts_at   timestamptz NOT NULL,
    ends_at     timestamptz NOT NULL,
    item_count  int NOT NULL DEFAULT 0
);
CREATE INDEX moments_source_idx ON moments(source_id, starts_at);

CREATE TABLE source_items (
    source_id           uuid NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    file_id             uuid NOT NULL REFERENCES drive_files(id),
    folder_id           uuid REFERENCES source_folders(id) ON DELETE SET NULL,
    status              text NOT NULL DEFAULT 'available', -- available | missing
    moment_id           uuid REFERENCES moments(id) ON DELETE SET NULL,
    duplicate_group_id  uuid,
    is_dup_primary      boolean NOT NULL DEFAULT true,
    hidden              boolean NOT NULL DEFAULT false,
    first_seen_at       timestamptz NOT NULL DEFAULT now(),
    last_seen_at        timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source_id, file_id)
);
CREATE INDEX source_items_file_idx ON source_items(file_id);

-- ---------- user organisation ----------
CREATE TABLE favorites (
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_id     uuid NOT NULL REFERENCES drive_files(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, file_id)
);

CREATE TABLE albums (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title          text NOT NULL,
    cover_file_id  uuid REFERENCES drive_files(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX albums_user_idx ON albums(user_id);

CREATE TABLE album_items (
    album_id   uuid NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    file_id    uuid NOT NULL REFERENCES drive_files(id),
    source_id  uuid REFERENCES sources(id) ON DELETE SET NULL, -- which credential fetches the original
    position   double precision NOT NULL,
    added_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (album_id, file_id)
);

CREATE TABLE share_links (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token           text NOT NULL UNIQUE,    -- random 128-bit, base64url
    album_id        uuid NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    allow_download  boolean NOT NULL DEFAULT true,
    expires_at      timestamptz,
    revoked_at      timestamptz,
    view_count      bigint NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- ---------- import bookkeeping ----------
CREATE TABLE import_runs (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id    uuid NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('import', 'sync')),
    status       text NOT NULL DEFAULT 'running', -- running | done | failed
    listed       int NOT NULL DEFAULT 0,
    thumbnailed  int NOT NULL DEFAULT 0,
    failed       int NOT NULL DEFAULT 0,
    started_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz
);
CREATE INDEX import_runs_source_idx ON import_runs(source_id, started_at DESC);

CREATE TABLE import_errors (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id         uuid NOT NULL REFERENCES import_runs(id) ON DELETE CASCADE,
    drive_file_id  text,
    name           text,
    reason         text NOT NULL
);

-- +goose Down
DROP TABLE import_errors, import_runs, share_links, album_items, albums, favorites,
           source_items, moments, source_folders, sources, drive_files,
           sessions, google_credentials, users;
