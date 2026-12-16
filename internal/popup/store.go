package popup

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNotFound = errors.New("not found")

// insertPopup は、p を行動の条件とともに新しいポップアップとして登録し、配信サーバーが付けた ID を返す。
// img があれば、p.ImageHash が指す画像として保存する。
func insertPopup(ctx context.Context, pool *pgxpool.Pool, p Popup, img *uploadedImage) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := insertImage(ctx, tx, img); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO popups (
				popup_id, headline, body, image_hash, image_url, button_label, button_url,
				path, path_match, starts_at, ends_at, registered_at, behavior_match
			)
			VALUES (
				gen_random_uuid(), $1, $2, decode(nullif($3, ''), 'hex'), nullif($4, ''), $5, $6,
				$7, $8, $9, $10, now(), $11
			)
			RETURNING popup_id::text`,
			p.Headline, p.Body, p.ImageHash, p.ImageURL, p.ButtonLabel, p.ButtonURL,
			p.Path, p.PathMatch, p.StartsAt, p.EndsAt, p.BehaviorMatch).Scan(&id)
		if err != nil {
			return err
		}
		return insertBehaviorConditions(ctx, tx, id, p.BehaviorConditions)
	})
	return id, err
}

// updatePopup は、ID が p.ID のポップアップを、行動の条件も含めて p の値に変える。登録日時は変えない。
// img があれば、p.ImageHash が指す画像として保存する。ポップアップがなければ errNotFound を返す。
func updatePopup(ctx context.Context, pool *pgxpool.Pool, p Popup, img *uploadedImage) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := insertImage(ctx, tx, img); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE popups
			SET headline = $2, body = $3, image_hash = decode(nullif($4, ''), 'hex'), image_url = nullif($5, ''),
				button_label = $6, button_url = $7, path = $8, path_match = $9, starts_at = $10, ends_at = $11,
				behavior_match = $12
			WHERE popup_id = $1`,
			p.ID, p.Headline, p.Body, p.ImageHash, p.ImageURL,
			p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.StartsAt, p.EndsAt, p.BehaviorMatch)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM popup_behavior_conditions WHERE popup_id = $1`, p.ID); err != nil {
			return err
		}
		return insertBehaviorConditions(ctx, tx, p.ID, p.BehaviorConditions)
	})
}

// insertBehaviorConditions は、conditions を、ID が popupID のポップアップの行動の条件として、並びの順に保存する。
func insertBehaviorConditions(ctx context.Context, tx pgx.Tx, popupID string, conditions []BehaviorCondition) error {
	for i, c := range conditions {
		_, err := tx.Exec(ctx, `
			INSERT INTO popup_behavior_conditions (popup_id, ordinal, event_name, path, path_match, times, comparison, days)
			VALUES ($1, $2, nullif($3, ''), nullif($4, ''), nullif($5, ''), $6, $7, nullif($8, 0))`,
			popupID, i+1, c.EventName, c.Path, c.PathMatch, c.Times, c.Comparison, c.Days)
		if err != nil {
			return err
		}
	}
	return nil
}

// insertImage は、img がまだなければ保存する。img が nil なら何もしない。
func insertImage(ctx context.Context, tx pgx.Tx, img *uploadedImage) error {
	if img == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO images (hash, content_type, content, width, height)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (hash) DO NOTHING`,
		img.hash[:], img.contentType, img.content, img.width, img.height)
	return err
}

// getPopup は、ID が id のポップアップを返す。ポップアップがなければ errNotFound を返す。
func getPopup(ctx context.Context, pool *pgxpool.Pool, id string) (Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, path, path_match, starts_at, ends_at, registered_at, behavior_match,
			(
				SELECT json_agg(c ORDER BY c.ordinal)
				FROM popup_behavior_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS behavior_conditions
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
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, path, path_match, starts_at, ends_at, registered_at, behavior_match,
			(
				SELECT json_agg(c ORDER BY c.ordinal)
				FROM popup_behavior_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS behavior_conditions
		FROM popups
		ORDER BY registered_at DESC, popup_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Popup])
}

// userRanges は、$1 のビジターの最新の期間のユーザーの期間を ranges とする。ログインしていなければ最新の期間だけである。
const userRanges = `
	latest AS (
		SELECT started_at, ended_at, user_id
		FROM user_periods
		WHERE visitor_id = $1
		ORDER BY started_at DESC
		LIMIT 1
	),
	ranges AS (
		SELECT visitor_id, started_at, ended_at FROM user_periods WHERE user_id = (SELECT user_id FROM latest)
		UNION ALL
		SELECT $1, started_at, ended_at FROM latest WHERE user_id IS NULL
		UNION ALL
		SELECT $1, '-infinity', NULL WHERE NOT EXISTS (SELECT FROM latest)
	)`

// popupsNotShown は、at が配信期間に入り、visitorID のビジターの最新の期間のユーザーにまだ表示していないポップアップを、登録日時の新しい順に返す。
func popupsNotShown(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) ([]Popup, error) {
	// 担当者は配信期間を分の単位で入力するので、終了日時の分の終わりまでを配信期間とする。
	// LATERAL にすると、PostgreSQL は、ポップアップごとに、配信期間の開始以降の月の部分インデックスだけを引く。
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`
		SELECT
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, path, path_match, starts_at, ends_at, registered_at, behavior_match,
			(
				SELECT json_agg(c ORDER BY c.ordinal)
				FROM popup_behavior_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS behavior_conditions
		FROM popups
		LEFT JOIN LATERAL (
			SELECT true AS shown
			FROM ranges, LATERAL (
				SELECT
				FROM events
				WHERE name = 'popup_impression' AND visitor_id = ranges.visitor_id
					AND params ->> 'popup_id' = popups.popup_id::text
					AND occurred_at >= greatest(popups.starts_at, ranges.started_at)
					AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
				LIMIT 1
			) AS impression
			LIMIT 1
		) AS impression ON true
		WHERE starts_at <= $2 AND $2 < ends_at + interval '1 minute' AND impression.shown IS NULL
		ORDER BY registered_at DESC, popup_id`, visitorID, at)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Popup])
}

// sessionStart は、visitorID のビジターの最新の期間のユーザーが at に起こしたイベントを含むセッションの、最初のイベントの発生日時を返す。
// セッションは、ユーザーのすべての期間のイベントを合わせた時系列で区切る。
func sessionStart(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) (time.Time, error) {
	// 直前 30 分以内のイベントの間隔はどれも 30 分未満なので、このクエリは、その中で最も古いイベントまで一度に移る。
	// 移る回数は、イベントの数ではなく、セッションの長さで決まる。
	var start time.Time
	err := pool.QueryRow(ctx, `
		WITH RECURSIVE`+userRanges+`,
		session (occurred_at) AS (
			SELECT $2::timestamptz
			UNION ALL
			SELECT earliest.occurred_at
			FROM session, LATERAL (
				SELECT min(range_earliest.occurred_at) AS occurred_at
				FROM ranges, LATERAL (
					SELECT min(occurred_at) AS occurred_at
					FROM events
					WHERE visitor_id = ranges.visitor_id
						AND occurred_at > session.occurred_at - interval '30 minutes'
						AND occurred_at < session.occurred_at
						AND occurred_at >= ranges.started_at
						AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
				) AS range_earliest
			) AS earliest
			WHERE earliest.occurred_at IS NOT NULL
		)
		SELECT min(occurred_at) FROM session`, visitorID, at).Scan(&start)
	return start, err
}

// countEvents は、visitorID のビジターの最新の期間のユーザーが from から to までに起こした name のイベントを、新しい順に limit 件まで数える。
func countEvents(ctx context.Context, pool *pgxpool.Pool, visitorID, name string, from, to time.Time, limit int) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `
		WITH`+userRanges+`
		SELECT count(*)
		FROM (
			SELECT
			FROM ranges, LATERAL (
				SELECT
				FROM events
				WHERE visitor_id = ranges.visitor_id AND name = $2
					AND occurred_at BETWEEN greatest($3, ranges.started_at) AND $4
					AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
				ORDER BY occurred_at DESC
				LIMIT $5
			) AS newest_in_range
			LIMIT $5
		) AS newest`, visitorID, name, from, to, limit).Scan(&count)
	return count, err
}

// pageViewAt は、1 件のページビューの URL のパスと発生日時である。
type pageViewAt struct {
	path       string
	occurredAt time.Time
}

// pageViewsBetween は、visitorID のビジターの最新の期間のユーザーの from から to までのページビューを、新しい順に limit 件まで返す。
func pageViewsBetween(ctx context.Context, pool *pgxpool.Pool, visitorID string, from, to time.Time, limit int) ([]pageViewAt, error) {
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`
		SELECT url, occurred_at
		FROM ranges, LATERAL (
			SELECT url, occurred_at
			FROM events
			WHERE visitor_id = ranges.visitor_id AND name = $2
				AND occurred_at BETWEEN greatest($3, ranges.started_at) AND $4
				AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
			ORDER BY occurred_at DESC
			LIMIT $5
		) AS newest_in_range
		ORDER BY occurred_at DESC
		LIMIT $5`, visitorID, pageView, from, to, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (pageViewAt, error) {
		var rawURL string
		var v pageViewAt
		if err := row.Scan(&rawURL, &v.occurredAt); err != nil {
			return pageViewAt{}, err
		}
		// collect は、解釈できない URL のイベントも記録するので、pageViewsBetween は、そのイベントのパスを空の文字列として返す。
		if u, err := url.Parse(rawURL); err == nil {
			v.path = u.Path
		}
		return v, nil
	})
}

// getImage は、ハッシュが hash の画像を返す。画像がなければ errNotFound を返す。
func getImage(ctx context.Context, pool *pgxpool.Pool, hash string) (storedImage, error) {
	var img storedImage
	err := pool.QueryRow(ctx, `SELECT content_type, content FROM images WHERE hash = decode($1, 'hex')`, hash).
		Scan(&img.contentType, &img.content)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedImage{}, errNotFound
	}
	return img, err
}
