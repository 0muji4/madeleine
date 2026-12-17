-- +goose Up
-- screen_name is the app's screen where the event occurred. The website's events have a URL and an empty screen_name.
ALTER TABLE events ADD COLUMN screen_name text NOT NULL DEFAULT '';
