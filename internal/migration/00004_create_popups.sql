-- +goose Up
CREATE TABLE images (
    hash bytea PRIMARY KEY CHECK (length(hash) = 32),
    content_type text NOT NULL,
    content bytea NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL
);
CREATE TABLE popups (
    popup_id uuid PRIMARY KEY,
    headline text NOT NULL CHECK (headline <> ''),
    body text NOT NULL,
    image_hash bytea REFERENCES images,
    image_url text,
    button_label text NOT NULL CHECK (button_label <> ''),
    button_url text NOT NULL CHECK (button_url <> ''),
    path text NOT NULL CHECK (path LIKE '/%'),
    path_match text NOT NULL CHECK (path_match IN ('exact', 'prefix')),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    registered_at timestamptz NOT NULL,
    CHECK (image_hash IS NULL OR image_url IS NULL)
);
