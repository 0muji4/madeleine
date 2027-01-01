-- +goose Up
-- reserved_values are the values, from 0 to 99, of the users who take part in the comparison of the popup.
-- Half of these users are shown the popup. It is NULL when the popup is delivered to every user.
ALTER TABLE popups
    DROP COLUMN holdout_percent,
    ADD COLUMN reserved_values smallint[] CHECK (0 <= ALL (reserved_values) AND 99 >= ALL (reserved_values)),
    ADD CONSTRAINT popups_reserve_two_equal_groups
        CHECK (cardinality(reserved_values) BETWEEN 2 AND 100 AND cardinality(reserved_values) % 2 = 0);
