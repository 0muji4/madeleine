// Package reference は、記録したイベントをエンジニアが参照するページを提供する。
package reference

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pages は、記録したイベントを参照するページである。
type Pages struct {
	pool     *pgxpool.Pool
	location *time.Location
}

// NewPages は、pool のデータベースに記録したイベントを参照するページを返す。
// ページで指定する日付は、location の日付として扱う。
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location}
}
