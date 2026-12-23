-- +goose Up
-- Among the candidates, the delivery server chooses the popup with the highest priority: 1 is low, 2 medium and 3 high.
-- The default gives the popups registered so far the medium priority without rewriting their rows.
ALTER TABLE popups ADD COLUMN priority smallint NOT NULL DEFAULT 2 CHECK (priority BETWEEN 1 AND 3);
