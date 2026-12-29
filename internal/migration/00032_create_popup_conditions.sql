-- +goose Up
DROP TABLE popup_behavior_parameter_conditions;
DROP TABLE popup_behavior_conditions;
DROP TABLE popup_user_property_conditions;
ALTER TABLE popups
    DROP COLUMN behavior_match,
    DROP COLUMN first_used_from,
    DROP COLUMN first_used_before,
    DROP COLUMN languages,
    DROP COLUMN countries,
    DROP COLUMN app_version_from,
    DROP COLUMN app_version_before;

-- The audience of each popup. A user matches the audience when the user meets all the shared conditions, which have group_number 0,
-- and all the conditions of at least one of the other groups. A popup without other groups needs only the shared conditions.
-- item is what the condition is about, and comparison decides which of the columns from string_values has the value to compare with.
CREATE TABLE popup_conditions (
    popup_id uuid NOT NULL REFERENCES popups,
    group_number smallint NOT NULL CHECK (group_number >= 0),
    ordinal smallint NOT NULL,
    item text NOT NULL,
    comparison text NOT NULL,
    event_name text CHECK (event_name <> ''),
    path text CHECK (path LIKE '/%'),
    path_match text CHECK (path_match IN ('exact', 'prefix')),
    times integer CHECK (times >= 1),
    -- NULL means "this session".
    past_days integer CHECK (past_days BETWEEN 1 AND 30),
    property_name text REFERENCES user_property_names,
    string_values text[],
    includes_no_value boolean NOT NULL,
    number double precision,
    time timestamptz,
    days integer CHECK (days >= 1),
    version text,
    PRIMARY KEY (popup_id, group_number, ordinal),
    CONSTRAINT comparison_of_item CHECK (CASE item
        WHEN 'behavior' THEN comparison IN ('at_least', 'less_than')
        WHEN 'first_use' THEN comparison IN ('from', 'before', 'days_at_least', 'days_less_than')
        WHEN 'language' THEN comparison IN ('in', 'not_in')
        WHEN 'country' THEN comparison IN ('in', 'not_in')
        WHEN 'app_version' THEN comparison IN ('from', 'before', 'no_value')
        WHEN 'user_property' THEN comparison IN ('in', 'not_in', 'at_least', 'at_most', 'greater_than', 'less_than', 'days_at_least', 'days_less_than', 'no_value')
        ELSE false
    END),
    -- A behavior condition counts either the events with a name or the page views of a path.
    CONSTRAINT event_name_or_path CHECK (num_nonnulls(event_name, path) = CASE item WHEN 'behavior' THEN 1 ELSE 0 END),
    CONSTRAINT path_has_match CHECK ((path IS NULL) = (path_match IS NULL)),
    CONSTRAINT behavior_has_times CHECK ((item = 'behavior') = (times IS NOT NULL)),
    CONSTRAINT past_days_of_behavior CHECK (item = 'behavior' OR past_days IS NULL),
    CONSTRAINT user_property_has_name CHECK ((item = 'user_property') = (property_name IS NOT NULL)),
    CONSTRAINT list_has_strings CHECK ((comparison IN ('in', 'not_in')) = (string_values IS NOT NULL)),
    CONSTRAINT list_not_empty CHECK (cardinality(string_values) > 0 OR includes_no_value OR string_values IS NULL),
    CONSTRAINT no_value_in_list CHECK (string_values IS NOT NULL OR NOT includes_no_value),
    CONSTRAINT number_comparison_has_number CHECK
        ((item = 'user_property' AND comparison IN ('at_least', 'at_most', 'greater_than', 'less_than')) = (number IS NOT NULL)),
    CONSTRAINT first_use_range_has_time CHECK ((item = 'first_use' AND comparison IN ('from', 'before')) = (time IS NOT NULL)),
    CONSTRAINT day_comparison_has_days CHECK ((comparison IN ('days_at_least', 'days_less_than')) = (days IS NOT NULL)),
    CONSTRAINT version_range_has_version CHECK ((item = 'app_version' AND comparison IN ('from', 'before')) = (version IS NOT NULL))
);

-- An event counts for a behavior condition only when it meets all the condition's parameter conditions.
CREATE TABLE popup_parameter_conditions (
    popup_id uuid NOT NULL,
    group_number smallint NOT NULL,
    condition_ordinal smallint NOT NULL,
    ordinal smallint NOT NULL,
    name text NOT NULL CHECK (name <> ''),
    comparison text NOT NULL CHECK (comparison IN ('in', 'not_in', 'is', 'at_least', 'at_most', 'greater_than', 'less_than', 'no_value')),
    string_values text[],
    includes_no_value boolean NOT NULL,
    number double precision,
    bool boolean,
    PRIMARY KEY (popup_id, group_number, condition_ordinal, ordinal),
    FOREIGN KEY (popup_id, group_number, condition_ordinal) REFERENCES popup_conditions ON DELETE CASCADE,
    CONSTRAINT list_has_strings CHECK ((comparison IN ('in', 'not_in')) = (string_values IS NOT NULL)),
    CONSTRAINT list_not_empty CHECK (cardinality(string_values) > 0 OR includes_no_value OR string_values IS NULL),
    CONSTRAINT no_value_in_list CHECK (string_values IS NOT NULL OR NOT includes_no_value),
    CONSTRAINT number_comparison_has_number CHECK ((comparison IN ('at_least', 'at_most', 'greater_than', 'less_than')) = (number IS NOT NULL)),
    CONSTRAINT boolean_comparison_has_boolean CHECK ((comparison = 'is') = (bool IS NOT NULL))
);

-- A user property can also be a time.
ALTER TABLE user_properties
    ADD COLUMN time_value timestamptz,
    DROP CONSTRAINT user_properties_check,
    ADD CHECK (num_nonnulls(string_value, number_value, time_value) <= 1);
