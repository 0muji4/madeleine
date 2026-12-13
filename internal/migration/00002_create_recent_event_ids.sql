-- +goose Up
CREATE TABLE recent_event_ids (
    event_id uuid PRIMARY KEY,
    received_at timestamptz NOT NULL
);
CREATE INDEX ON recent_event_ids (received_at);
