-- +goose Up
-- The days whose events the delivery server exported to object storage. It drops a monthly table of events only after all its days are here.
CREATE TABLE exported_event_days (
    day date PRIMARY KEY,
    exported_at timestamptz NOT NULL
);
