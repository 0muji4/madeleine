-- +goose Up
-- One row per popup_impression or popup_holdout. The delivery server keeps these rows after it drops the months of events,
-- so that a popup stays removed from a user's candidates.
CREATE TABLE shown_popups (
    visitor_id text NOT NULL,
    popup_id text NOT NULL,
    shown_at timestamptz NOT NULL
);

CREATE INDEX shown_popups_by_visitor ON shown_popups (visitor_id, popup_id, shown_at);

INSERT INTO shown_popups (visitor_id, popup_id, shown_at)
SELECT visitor_id, params ->> 'popup_id', occurred_at
FROM events
WHERE name IN ('popup_impression', 'popup_holdout') AND params ->> 'popup_id' IS NOT NULL;

DROP INDEX events_popup_exposures;
