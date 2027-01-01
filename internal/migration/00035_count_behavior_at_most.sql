-- +goose Up
ALTER TABLE popup_conditions
    DROP CONSTRAINT comparison_of_item,
    ADD CONSTRAINT comparison_of_item CHECK (CASE item
        WHEN 'behavior' THEN comparison IN ('at_least', 'at_most')
        WHEN 'first_use' THEN comparison IN ('from', 'before', 'days_at_least', 'days_less_than')
        WHEN 'language' THEN comparison IN ('in', 'not_in')
        WHEN 'country' THEN comparison IN ('in', 'not_in')
        WHEN 'app_version' THEN comparison IN ('from', 'before', 'no_value')
        WHEN 'user_property' THEN comparison IN ('in', 'not_in', 'at_least', 'at_most', 'greater_than', 'less_than', 'days_at_least', 'days_less_than', 'no_value')
        ELSE false
    END),
    DROP CONSTRAINT popup_conditions_times_check,
    -- Every user meets "at least 0 times".
    ADD CHECK (times >= CASE comparison WHEN 'at_most' THEN 0 ELSE 1 END);
