// Package migration は、配信サーバーのデータベースのスキーマを変更するマイグレーションを持つ。
package migration

import (
	"context"
	"embed"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Files は、マイグレーションファイルである。
//
//go:embed *.sql
var Files embed.FS

// Apply は、pool のデータベースに、適用していないマイグレーションを番号の順に適用する。
func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	// db は SQL を実行するたびに pool から接続を借りるだけなので、db を閉じても、配信サーバーがイベントの記録に使う pool は閉じない。
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, Files)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
