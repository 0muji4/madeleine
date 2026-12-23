-- +goose Up
-- A popup with redisplay_days is shown again to the same user once redisplay_days × 24 hours have passed since the last display.
-- A popup without it is shown to the same user only once.
ALTER TABLE popups ADD COLUMN redisplay_days smallint CHECK (redisplay_days BETWEEN 1 AND 365);

