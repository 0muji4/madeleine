-- +goose Up
-- When the delivery server decides the popups to show, it searches for the popup_impression events of a visitor and popup pair since the start of the delivery period.
-- PostgreSQL updates this index only when it records a popup_impression.
CREATE INDEX events_popup_impressions ON events (visitor_id, (params ->> 'popup_id'), occurred_at)
    WHERE name = 'popup_impression';
