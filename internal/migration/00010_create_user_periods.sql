-- +goose Up
-- Periods of a visitor ID's events, separated by logouts and by logins with another user ID, from started_at up to just before ended_at.
-- The first period starts at -infinity. ended_at of the latest period and user_id of a period without login are NULL.
CREATE TABLE user_periods (
    visitor_id text NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz CHECK (ended_at > started_at),
    user_id text CHECK (user_id <> ''),
    PRIMARY KEY (visitor_id, started_at)
);

CREATE INDEX user_periods_by_user ON user_periods (user_id) WHERE user_id IS NOT NULL;
