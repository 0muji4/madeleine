-- +goose Up
-- holdout_percent is the percentage of the users who match the delivery conditions that the delivery server assigns to the control group.
-- Popups registered before this column have no control group.
ALTER TABLE popups
    ADD COLUMN holdout_percent smallint NOT NULL DEFAULT 0 CHECK (holdout_percent BETWEEN 0 AND 50);
