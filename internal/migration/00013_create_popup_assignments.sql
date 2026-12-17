-- +goose Up
-- The control group assignment of each user for a popup. The delivery server never changes a row, so a user keeps the group when the percentage changes.
-- user_key is 'u:' and the user ID, or 'v:' and the visitor ID while the user is not logged in.
CREATE TABLE popup_assignments (
    popup_id uuid NOT NULL REFERENCES popups,
    user_key text NOT NULL,
    holdout boolean NOT NULL,
    assigned_at timestamptz NOT NULL,
    PRIMARY KEY (popup_id, user_key)
);
