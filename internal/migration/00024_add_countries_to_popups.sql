-- +goose Up
-- countries holds uppercase two-letter country codes of ISO 3166-1. NULL means every country.
ALTER TABLE popups
    ADD COLUMN countries text[] CHECK (cardinality(countries) > 0);
