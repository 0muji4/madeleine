-- +goose Up
-- Behavior conditions with event parameter conditions check each event's parameters. This index includes params,
-- as it includes url for page view conditions, so that the delivery server checks them without reading the table.
DROP INDEX events_by_name;
CREATE INDEX events_by_name ON events (visitor_id, name, occurred_at) INCLUDE (url, params);
