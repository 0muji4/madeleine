-- +goose Up
-- goal_event_name is the event that the popup encourages, and goal_days is the number of days after matching the delivery conditions in which it counts.
ALTER TABLE popups
    ADD COLUMN goal_event_name text CHECK (goal_event_name <> ''),
    ADD COLUMN goal_days smallint CHECK (goal_days BETWEEN 1 AND 30),
    ADD CONSTRAINT popups_goal_check CHECK ((goal_event_name IS NULL) = (goal_days IS NULL));
