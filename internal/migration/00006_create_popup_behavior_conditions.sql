-- +goose Up
-- A popup without behavior conditions matches "all" of zero conditions, so only its target page and delivery period decide whether it is shown.
ALTER TABLE popups
    ADD COLUMN behavior_match text NOT NULL DEFAULT 'all' CHECK (behavior_match IN ('all', 'any'));
CREATE TABLE popup_behavior_conditions (
    popup_id uuid NOT NULL REFERENCES popups,
    ordinal smallint NOT NULL,
    event_name text CHECK (event_name <> ''),
    path text CHECK (path LIKE '/%'),
    path_match text CHECK (path_match IN ('exact', 'prefix')),
    times integer NOT NULL CHECK (times >= 1),
    comparison text NOT NULL CHECK (comparison IN ('at_least', 'less_than')),
    PRIMARY KEY (popup_id, ordinal),
    -- A page view condition specifies a URL path and how to match it, instead of an event name.
    CONSTRAINT event_name_or_path CHECK ((event_name IS NULL) <> (path IS NULL)),
    CONSTRAINT path_has_match CHECK ((path IS NULL) = (path_match IS NULL))
);
