-- +goose Up
-- The delivery server creates new partitions with these storage parameters. This sets them on the partitions that already exist.
-- +goose StatementBegin
DO $$
DECLARE
    partition regclass;
BEGIN
    FOR partition IN SELECT inhrelid::regclass FROM pg_inherits WHERE inhparent = 'events'::regclass LOOP
        EXECUTE format('ALTER TABLE %s SET (autovacuum_vacuum_insert_scale_factor = 0, autovacuum_vacuum_insert_threshold = 1000000)', partition);
    END LOOP;
END
$$;
-- +goose StatementEnd
