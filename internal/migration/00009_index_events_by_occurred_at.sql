-- +goose Up
-- 配信サーバーは、起動するとき、過去 30 分間に発生したイベントを読み出してライブビューの集計を作り直す。
-- イベントはおおむね発生日時の順に記録されるので、BRIN インデックスで、読み出すページの範囲を絞れる。
CREATE INDEX events_by_occurred_at ON events USING brin (occurred_at);
