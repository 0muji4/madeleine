-- +goose Up
-- The results page of a popup reads its popup_impression and popup_holdout events.
CREATE INDEX events_popup_exposures_by_popup ON events ((params ->> 'popup_id'), occurred_at)
    WHERE name IN ('popup_impression', 'popup_holdout');
