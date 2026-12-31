-- +goose Up
-- A popup without button_color has the color of the template.
ALTER TABLE popups ADD COLUMN button_color text CHECK (button_color ~ '^#[0-9a-fA-F]{6}$');
