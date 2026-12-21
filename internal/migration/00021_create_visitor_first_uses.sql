-- +goose Up
-- The occurrence time of the earliest recorded event of each visitor ID. The delivery server keeps these rows after it drops the months of events.
CREATE TABLE visitor_first_uses (
    visitor_id text PRIMARY KEY,
    first_used_at timestamptz NOT NULL
);

INSERT INTO visitor_first_uses (visitor_id, first_used_at)
SELECT visitor_id, min(occurred_at) FROM events GROUP BY visitor_id;

-- A popup shows only to users whose first-use time is at or after first_used_from and before first_used_before. NULL means no limit.
ALTER TABLE popups
    ADD COLUMN first_used_from timestamptz,
    ADD COLUMN first_used_before timestamptz,
    ADD CHECK (first_used_before > first_used_from);
