-- +goose Up
-- days is the number of days over which a behavior condition counts events. Rows without a value count events in "this session" as before.
ALTER TABLE popup_behavior_conditions
    ADD COLUMN days smallint CHECK (days BETWEEN 1 AND 30);
