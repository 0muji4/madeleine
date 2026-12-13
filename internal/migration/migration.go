// Package migration は、配信サーバーのデータベースのスキーマを変更するマイグレーションを持つ。
//
// マイグレーションは、goose の形式の SQL ファイルとしてこのディレクトリに置く。
// ファイル名の先頭の番号の順に適用する。
package migration

import (
	"context"
	"embed"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Files は、マイグレーションの SQL ファイルである。
//
//go:embed *.sql
var Files embed.FS

// Apply は、pool のデータベースに、適用していないマイグレーションを番号の順に適用する。
func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	// db を閉じても pool は閉じない。
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, Files)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
