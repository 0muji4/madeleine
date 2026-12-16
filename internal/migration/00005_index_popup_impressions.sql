-- +goose Up
-- 配信サーバーは、表示するポップアップを決めるとき、ビジターとポップアップの組で、配信期間の開始以降の popup_impression を検索する。
-- PostgreSQL は、popup_impression を記録するときだけ、このインデックスを更新する。
CREATE INDEX events_popup_impressions ON events (visitor_id, (params ->> 'popup_id'), occurred_at)
    WHERE name = 'popup_impression';
