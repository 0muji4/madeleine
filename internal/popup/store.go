package popup

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNotFound = errors.New("not found")

// popupColumns selects the columns of popups as the fields of Popup.
const popupColumns = `
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, coalesce(button_color, '') AS button_color, coalesce(path, '') AS path, coalesce(path_match, '') AS path_match,
			coalesce(ios_screen, '') AS ios_screen, coalesce(android_screen, '') AS android_screen,
			starts_at, ends_at, registered_at, holdout_percent,
			coalesce(conversion_event_name, '') AS conversion_event_name, coalesce(conversion_window_days, 0) AS conversion_window_days,
			coalesce(redisplay_days, 0) AS redisplay_days, priority,
			(
				SELECT coalesce(json_agg(to_jsonb(c) || jsonb_build_object('parameter_conditions', (
					SELECT json_agg(pc ORDER BY pc.ordinal)
					FROM popup_parameter_conditions AS pc
					WHERE pc.popup_id = c.popup_id AND pc.group_number = c.group_number AND pc.condition_ordinal = c.ordinal
				)) ORDER BY c.group_number, c.ordinal), '[]')
				FROM popup_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS audience`

// insertPopup registers p as a new popup and returns the ID that the delivery server assigned.
func insertPopup(ctx context.Context, pool *pgxpool.Pool, p Popup) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO popups (
				popup_id, headline, body, image_hash, image_url, button_label, button_url,
				path, path_match, ios_screen, android_screen, starts_at, ends_at, registered_at, holdout_percent,
				conversion_event_name, conversion_window_days, redisplay_days, priority, button_color
			)
			VALUES (
				gen_random_uuid(), $1, $2, decode(nullif($3, ''), 'hex'), nullif($4, ''), $5, $6,
				nullif($7, ''), nullif($8, ''), nullif($9, ''), nullif($10, ''), $11, $12, now(), $13,
				nullif($14, ''), nullif($15, 0), nullif($16, 0), $17, nullif($18, '')
			)
			RETURNING popup_id::text`,
			p.Headline, p.Body, p.ImageHash, p.ImageURL, p.ButtonLabel, p.ButtonURL,
			p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt, p.HoldoutPercent,
			p.ConversionEventName, p.ConversionWindowDays, p.RedisplayDays, p.Priority, p.ButtonColor).Scan(&id)
		if err != nil {
			return err
		}
		return insertAudience(ctx, tx, id, p.Audience)
	})
	return id, err
}

// updatePopup changes the popup whose ID is p.ID to the values of p. It does not change the registration time.
// If there is no such popup, it returns errNotFound.
func updatePopup(ctx context.Context, pool *pgxpool.Pool, p Popup) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE popups
			SET headline = $2, body = $3, image_hash = decode(nullif($4, ''), 'hex'), image_url = nullif($5, ''),
				button_label = $6, button_url = $7, path = nullif($8, ''), path_match = nullif($9, ''),
				ios_screen = nullif($10, ''), android_screen = nullif($11, ''), starts_at = $12, ends_at = $13,
				holdout_percent = $14, conversion_event_name = nullif($15, ''), conversion_window_days = nullif($16, 0),
				redisplay_days = nullif($17, 0), priority = $18, button_color = nullif($19, '')
			WHERE popup_id = $1`,
			p.ID, p.Headline, p.Body, p.ImageHash, p.ImageURL,
			p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt,
			p.HoldoutPercent, p.ConversionEventName, p.ConversionWindowDays, p.RedisplayDays, p.Priority, p.ButtonColor)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM popup_conditions WHERE popup_id = $1`, p.ID); err != nil {
			return err
		}
		return insertAudience(ctx, tx, p.ID, p.Audience)
	})
}

// insertAudience stores a, in order, as the audience of the popup whose ID is popupID.
func insertAudience(ctx context.Context, tx pgx.Tx, popupID string, a Audience) error {
	for number, conditions := range slices.Concat([][]Condition{a.Shared}, a.Groups) {
		for i, c := range conditions {
			if err := insertCondition(ctx, tx, popupID, number, i+1, c); err != nil {
				return err
			}
		}
	}
	return nil
}

// insertCondition stores c as the condition ordinal of the group groupNumber of the popup whose ID is popupID.
func insertCondition(ctx context.Context, tx pgx.Tx, popupID string, groupNumber, ordinal int, c Condition) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO popup_conditions (
			popup_id, group_number, ordinal, item, comparison, event_name, path, path_match, times, past_days,
			property_name, string_values, includes_no_value, number, time, days, version
		)
		VALUES (
			$1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), nullif($8, ''), nullif($9, 0), nullif($10, 0),
			nullif($11, ''), $12, $13, $14, $15, nullif($16, 0), nullif($17, '')
		)`,
		popupID, groupNumber, ordinal, c.Item, c.Comparison, c.EventName, c.Path, c.PathMatch, c.Times, c.PastDays,
		c.PropertyName, c.StringValues, c.IncludesNoValue, c.Number, c.Time, c.Days, c.Version)
	if err != nil {
		return err
	}
	for i, pc := range c.ParameterConditions {
		_, err := tx.Exec(ctx, `
			INSERT INTO popup_parameter_conditions (
				popup_id, group_number, condition_ordinal, ordinal, name, comparison, string_values, includes_no_value, number, bool
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			popupID, groupNumber, ordinal, i+1, pc.Name, pc.Comparison, pc.StringValues, pc.IncludesNoValue, pc.Number, pc.Bool)
		if err != nil {
			return err
		}
	}
	return nil
}

// insertImage stores img if it is not stored yet.
func insertImage(ctx context.Context, pool *pgxpool.Pool, img uploadedImage) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO images (hash, content_type, content, width, height)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (hash) DO NOTHING`,
		img.hash[:], img.contentType, img.content, img.width, img.height)
	return err
}

// getPopup returns the popup whose ID is id. If there is no such popup, it returns errNotFound.
func getPopup(ctx context.Context, pool *pgxpool.Pool, id string) (Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT`+popupColumns+`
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

// listPopups returns all popups, newest first.
func listPopups(ctx context.Context, pool *pgxpool.Pool) ([]Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT`+popupColumns+`
		FROM popups
		ORDER BY registered_at DESC, popup_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Popup])
}

// popupsNotShown returns, highest priority first and newest first among the same priority, the popups whose delivery period includes at
// and that are not yet shown to, or held out from, a user. lastShownAt is, by popup ID, the last time each popup was.
// A popup with RedisplayDays counts only the displays and holdouts within RedisplayDays × 24 hours before at.
func popupsNotShown(ctx context.Context, pool *pgxpool.Pool, lastShownAt map[string]time.Time, at time.Time) ([]Popup, error) {
	ids, times := make([]string, 0, len(lastShownAt)), make([]time.Time, 0, len(lastShownAt))
	for id, t := range lastShownAt {
		ids, times = append(ids, id), append(times, t)
	}
	// Marketers enter delivery periods in minutes, so the delivery period lasts until the end of the minute of its end time.
	rows, err := pool.Query(ctx, `
		SELECT`+popupColumns+`
		FROM popups
		WHERE starts_at <= $1 AND $1 < ends_at + interval '1 minute' AND NOT EXISTS (
			SELECT
			FROM unnest($2::text[], $3::timestamptz[]) AS last_shown (id, shown_at)
			WHERE id = popups.popup_id::text AND shown_at >= popups.starts_at
				AND (popups.redisplay_days IS NULL OR shown_at > $1::timestamptz - popups.redisplay_days * interval '24 hours')
		)
		ORDER BY priority DESC, registered_at DESC, popup_id`, at, ids, times)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Popup])
}

// getImage returns the image whose hash is hash. If there is no such image, it returns errNotFound.
func getImage(ctx context.Context, pool *pgxpool.Pool, hash string) (storedImage, error) {
	var img storedImage
	err := pool.QueryRow(ctx, `SELECT content_type, content FROM images WHERE hash = decode($1, 'hex')`, hash).
		Scan(&img.contentType, &img.content)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedImage{}, errNotFound
	}
	return img, err
}
