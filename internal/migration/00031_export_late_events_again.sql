-- +goose Up
-- The delivery server exported a month 1 day after it ended, but the app's SDK sends events up to 72 hours late.
-- Forget the exports of the last 3 days of each month that ran before 4 days passed, so that the next export replaces
-- their files with ones that include the late events. The rows of a detached table can no longer be read from events,
-- so keep the exports of a month whose table is not attached.
DELETE FROM exported_event_days
WHERE day >= (date_trunc('month', day::timestamp) + interval '1 month - 3 days')::date
  AND exported_at < (date_trunc('month', day::timestamp) + interval '1 month 4 days') AT TIME ZONE 'UTC'
  AND EXISTS (
    SELECT FROM pg_inherits
    WHERE inhparent = 'events'::regclass
      AND inhrelid = to_regclass(to_char(day, '"events_"YYYY_MM'))
      AND NOT inhdetachpending
  );
