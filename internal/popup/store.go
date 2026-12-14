package popup

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNotFound = errors.New("popup not found")

// insertPopup は、p を新しいポップアップとして登録する。ID は配信サーバーが付ける。
func insertPopup(ctx context.Context, pool *pgxpool.Pool, p Popup) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO popups (
			popup_id, headline, body, button_label, button_url,
			path, path_match, starts_at, ends_at, registered_at
		)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, now())`,
		p.Headline, p.Body, p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.StartsAt, p.EndsAt)
	return err
}

// updatePopup は、ID が p.ID のポップアップを p の値に変える。登録日時は変えない。
// ポップアップがなければ errNotFound を返す。
func updatePopup(ctx context.Context, pool *pgxpool.Pool, p Popup) error {
	tag, err := pool.Exec(ctx, `
		UPDATE popups
		SET headline = $2, body = $3, button_label = $4, button_url = $5,
			path = $6, path_match = $7, starts_at = $8, ends_at = $9
		WHERE popup_id = $1`,
		p.ID, p.Headline, p.Body, p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.StartsAt, p.EndsAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

// getPopup は、ID が id のポップアップを返す。ポップアップがなければ errNotFound を返す。
func getPopup(ctx context.Context, pool *pgxpool.Pool, id string) (Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			popup_id::text AS popup_id, headline, body,
			button_label, button_url, path, path_match, starts_at, ends_at, registered_at
		FROM popups
		WHERE popup_id = $1`, id)
	if err != nil {
		return Popup{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Popup])
	if errors.Is(err, pgx.ErrNoRows) {
		return Popup{}, errNotFound
	}
	return p, err
}

// listPopups は、すべてのポップアップを、登録日時の新しい順に返す。
func listPopups(ctx context.Context, pool *pgxpool.Pool) ([]Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			popup_id::text AS popup_id, headline, body,
			button_label, button_url, path, path_match, starts_at, ends_at, registered_at
		FROM popups
		ORDER BY registered_at DESC, popup_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Popup])
}
