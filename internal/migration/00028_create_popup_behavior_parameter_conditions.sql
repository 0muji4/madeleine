-- +goose Up
-- An event counts for a behavior condition only when it meets all the condition's parameter conditions.
-- comparison 'in' matches a string value that equals one of string_values, 'is' a boolean value that equals bool,
-- and the others compare a number value with number. A value of another type, or no value, does not match.
CREATE TABLE popup_behavior_parameter_conditions (
    popup_id uuid NOT NULL,
    condition_ordinal smallint NOT NULL,
    ordinal smallint NOT NULL,
    name text NOT NULL CHECK (name <> ''),
    comparison text NOT NULL CHECK (comparison IN ('in', 'is', 'at_least', 'at_most', 'greater_than', 'less_than')),
    string_values text[] CHECK (cardinality(string_values) > 0),
    number double precision,
    bool boolean,
    PRIMARY KEY (popup_id, condition_ordinal, ordinal),
    FOREIGN KEY (popup_id, condition_ordinal) REFERENCES popup_behavior_conditions ON DELETE CASCADE,
    CHECK ((comparison = 'in') = (string_values IS NOT NULL)),
    CHECK ((comparison = 'is') = (bool IS NOT NULL)),
    CHECK ((comparison IN ('in', 'is')) = (number IS NULL))
);
