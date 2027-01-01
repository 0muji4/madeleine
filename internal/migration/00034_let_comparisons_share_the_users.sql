-- +goose Up
-- treatment_percent is the percentage of the users who match the delivery conditions that are shown the popup when the marketer compares its effect.
-- The control group has the same percentage. Both columns are NULL when the popup is delivered to every user.
-- reserved_values are the values, from 0 to 99, of the users who take part in the comparison. Every user has one value, whatever the popup.
-- The delivery server reserves values that no other comparison with an overlapping delivery period has.
ALTER TABLE popups
    DROP COLUMN holdout_percent,
    ADD COLUMN treatment_percent smallint CHECK (treatment_percent BETWEEN 1 AND 50),
    ADD COLUMN reserved_values smallint[] CHECK (0 <= ALL (reserved_values) AND 99 >= ALL (reserved_values)),
    ADD CONSTRAINT popups_reserved_values_match_treatment_percent
        CHECK (coalesce(cardinality(reserved_values), 0) = 2 * coalesce(treatment_percent, 0));
