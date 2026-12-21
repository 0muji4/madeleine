-- +goose Up
-- languages holds lowercase language tags. The app versions hold the numbers of a version such as 3.2.0, without trailing zeros after the first number,
-- so that PostgreSQL compares them as versions. NULL means no condition.
ALTER TABLE popups
    ADD COLUMN languages text[] CHECK (cardinality(languages) > 0),
    ADD COLUMN app_version_from int[],
    ADD COLUMN app_version_before int[],
    ADD CHECK (app_version_before > app_version_from);
