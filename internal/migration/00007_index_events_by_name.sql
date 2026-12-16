-- +goose Up
-- 配信サーバーは、行動の条件を判定するとき、ビジターのイベントをイベント名ごとに新しい順に読み出す。
-- 配信サーバーは、ページビューの条件を URL のパスで判定する。このインデックスは、テーブルを読まずにパスを判定できるように、url も含む。
CREATE INDEX events_by_name ON events (visitor_id, name, occurred_at) INCLUDE (url);
