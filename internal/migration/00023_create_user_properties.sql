-- +goose Up
-- The names of user properties that the delivery server accepted. It accepts at most 25, so that names that differ per user, set by mistake, do not grow the tables.
CREATE TABLE user_property_names (
    name text PRIMARY KEY
);

-- The latest value of each user property of each user. user_key is the user key of control groups: u: and the user ID, or v: and the visitor ID.
-- A row without a value is a cleared value, which keeps a resent older value from being stored.
CREATE TABLE user_properties (
    user_key text NOT NULL,
    name text NOT NULL REFERENCES user_property_names,
    string_value text,
    number_value double precision,
    set_at timestamptz NOT NULL,
    PRIMARY KEY (user_key, name),
    CHECK (num_nonnulls(string_value, number_value) <= 1)
);

-- A popup is shown only to users who meet all its user property conditions.
-- comparison 'in' matches a string value that equals one of string_values. The others compare a number value with number.
CREATE TABLE popup_user_property_conditions (
    popup_id uuid NOT NULL REFERENCES popups,
    ordinal smallint NOT NULL,
    name text NOT NULL REFERENCES user_property_names,
    comparison text NOT NULL CHECK (comparison IN ('in', 'at_least', 'at_most', 'greater_than', 'less_than')),
    string_values text[] CHECK (cardinality(string_values) > 0),
    number double precision,
    PRIMARY KEY (popup_id, ordinal),
    CHECK ((comparison = 'in') = (string_values IS NOT NULL)),
    CHECK ((comparison = 'in') = (number IS NULL))
);
