-- +goose Up
DROP TABLE events;
CREATE TABLE events (
    event_id uuid NOT NULL,
    visitor_id text NOT NULL,
    name text NOT NULL,
    params jsonb NOT NULL,
    url text NOT NULL,
    occurred_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL
) PARTITION BY RANGE (occurred_at);
CREATE INDEX ON events (visitor_id, occurred_at, received_at);
