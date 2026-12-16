-- +goose Up
-- ビジター ID のイベントをログアウトと別のユーザー ID でのログインで区切った、started_at から ended_at の直前までの期間。
-- 最初の期間は -infinity から始まり、最新の期間の ended_at と、ログインしていない期間の user_id は NULL である。
CREATE TABLE user_periods (
    visitor_id text NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz CHECK (ended_at > started_at),
    user_id text CHECK (user_id <> ''),
    PRIMARY KEY (visitor_id, started_at)
);

CREATE INDEX user_periods_by_user ON user_periods (user_id) WHERE user_id IS NOT NULL;
