-- +goose Up
-- Export the days again whose files can lack late app events.
DELETE FROM exported_event_days
WHERE day >= (date_trunc('month', day::timestamp) + interval '1 month - 3 days')::date
  AND exported_at < (date_trunc('month', day::timestamp) + interval '1 month 4 days') AT TIME ZONE 'UTC'
  -- Exporting a detached month again would replace its files with empty ones.
  AND EXISTS (
    SELECT FROM pg_inherits
    WHERE inhparent = 'events'::regclass
      AND inhrelid = to_regclass(to_char(day, '"events_"YYYY_MM'))
      AND NOT inhdetachpending
  );
