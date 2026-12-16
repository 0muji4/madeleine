-- +goose Up
-- When the delivery server evaluates behavior conditions, it reads a visitor's events for each event name, newest first.
-- The delivery server evaluates page view conditions by URL path. This index includes url so that the path can be checked without reading the table.
CREATE INDEX events_by_name ON events (visitor_id, name, occurred_at) INCLUDE (url);
