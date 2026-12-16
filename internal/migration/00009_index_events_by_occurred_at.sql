-- +goose Up
-- At startup, the delivery server reads the events of the past 30 minutes to rebuild the live view aggregation.
-- Events are recorded roughly in order of occurrence time, so a BRIN index narrows down the range of pages to read.
CREATE INDEX events_by_occurred_at ON events USING brin (occurred_at);
