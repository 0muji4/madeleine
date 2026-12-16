-- +goose Up
-- days は、行動の条件の回数を数える日数である。値がない行は、これまでどおり「このセッション」で数える。
ALTER TABLE popup_behavior_conditions
    ADD COLUMN days smallint CHECK (days BETWEEN 1 AND 30);
