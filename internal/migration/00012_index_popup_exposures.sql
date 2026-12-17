-- +goose Up
-- popup_holdout removes a popup from the candidates as popup_impression does, so this index replaces the one for popup_impression alone.
CREATE INDEX events_popup_exposures ON events (visitor_id, (params ->> 'popup_id'), occurred_at)
    WHERE name IN ('popup_impression', 'popup_holdout');
DROP INDEX events_popup_impressions;
