-- +goose Up
-- The delivery server computes the group of a user from a hash, because the percentage cannot change after the delivery starts.
DROP TABLE popup_assignments;
