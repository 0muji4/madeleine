-- +goose Up
-- A popup is shown on each platform whose place is set: the path on the website, and the screen name in each app.
ALTER TABLE popups
    ALTER COLUMN path DROP NOT NULL,
    ALTER COLUMN path_match DROP NOT NULL,
    ADD COLUMN ios_screen text CHECK (ios_screen <> ''),
    ADD COLUMN android_screen text CHECK (android_screen <> ''),
    ADD CONSTRAINT popups_path_and_match_check CHECK ((path IS NULL) = (path_match IS NULL)),
    ADD CONSTRAINT popups_place_check CHECK (path IS NOT NULL OR ios_screen IS NOT NULL OR android_screen IS NOT NULL);
