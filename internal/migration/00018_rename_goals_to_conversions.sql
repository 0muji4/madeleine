-- +goose Up
-- conversion_event_name is the event that the popup encourages, and conversion_window_days is the number of days after matching the delivery conditions in which it counts.
ALTER TABLE popups RENAME COLUMN goal_event_name TO conversion_event_name;
ALTER TABLE popups RENAME COLUMN goal_days TO conversion_window_days;
ALTER TABLE popups RENAME CONSTRAINT popups_goal_check TO popups_conversion_check;
ALTER TABLE popups RENAME CONSTRAINT popups_goal_event_name_check TO popups_conversion_event_name_check;
ALTER TABLE popups RENAME CONSTRAINT popups_goal_days_check TO popups_conversion_window_days_check;
