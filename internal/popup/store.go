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

// insertPopup registers p as a new popup with its behavior conditions and returns the ID that the delivery server assigned.
// If img is given, it stores it as the image that p.ImageHash refers to.
func insertPopup(ctx context.Context, pool *pgxpool.Pool, p Popup, img *uploadedImage) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := insertImage(ctx, tx, img); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO popups (
				popup_id, headline, body, image_hash, image_url, button_label, button_url,
				path, path_match, ios_screen, android_screen, starts_at, ends_at, registered_at, behavior_match, holdout_percent,
				conversion_event_name, conversion_window_days
			)
			VALUES (
				gen_random_uuid(), $1, $2, decode(nullif($3, ''), 'hex'), nullif($4, ''), $5, $6,
				nullif($7, ''), nullif($8, ''), nullif($9, ''), nullif($10, ''), $11, $12, now(), $13, $14, nullif($15, ''), nullif($16, 0)
			)
			RETURNING popup_id::text`,
			p.Headline, p.Body, p.ImageHash, p.ImageURL, p.ButtonLabel, p.ButtonURL,
			p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt, p.BehaviorMatch, p.HoldoutPercent,
			p.ConversionEventName, p.ConversionWindowDays).Scan(&id)
		if err != nil {
			return err
		}
		return insertBehaviorConditions(ctx, tx, id, p.BehaviorConditions)
	})
	return id, err
}

// updatePopup changes the popup whose ID is p.ID to the values of p, including its behavior conditions. It does not change the registration time.
// If img is given, it stores it as the image that p.ImageHash refers to. If there is no such popup, it returns errNotFound.
func updatePopup(ctx context.Context, pool *pgxpool.Pool, p Popup, img *uploadedImage) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := insertImage(ctx, tx, img); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE popups
			SET headline = $2, body = $3, image_hash = decode(nullif($4, ''), 'hex'), image_url = nullif($5, ''),
				button_label = $6, button_url = $7, path = nullif($8, ''), path_match = nullif($9, ''),
				ios_screen = nullif($10, ''), android_screen = nullif($11, ''), starts_at = $12, ends_at = $13,
				behavior_match = $14, holdout_percent = $15, conversion_event_name = nullif($16, ''), conversion_window_days = nullif($17, 0)
			WHERE popup_id = $1`,
			p.ID, p.Headline, p.Body, p.ImageHash, p.ImageURL,
			p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt, p.BehaviorMatch, p.HoldoutPercent,
			p.ConversionEventName, p.ConversionWindowDays)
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

// insertBehaviorConditions stores conditions, in order, as the behavior conditions of the popup whose ID is popupID.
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

// insertImage stores img if it is not stored yet. It does nothing if img is nil.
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

// getPopup returns the popup whose ID is id. If there is no such popup, it returns errNotFound.
func getPopup(ctx context.Context, pool *pgxpool.Pool, id string) (Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, coalesce(path, '') AS path, coalesce(path_match, '') AS path_match,
			coalesce(ios_screen, '') AS ios_screen, coalesce(android_screen, '') AS android_screen,
			starts_at, ends_at, registered_at, behavior_match, holdout_percent,
			coalesce(conversion_event_name, '') AS conversion_event_name, coalesce(conversion_window_days, 0) AS conversion_window_days,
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

// listPopups returns all popups, newest first.
func listPopups(ctx context.Context, pool *pgxpool.Pool) ([]Popup, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, coalesce(path, '') AS path, coalesce(path_match, '') AS path_match,
			coalesce(ios_screen, '') AS ios_screen, coalesce(android_screen, '') AS android_screen,
			starts_at, ends_at, registered_at, behavior_match, holdout_percent,
			coalesce(conversion_event_name, '') AS conversion_event_name, coalesce(conversion_window_days, 0) AS conversion_window_days,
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

// userRanges defines ranges as the periods of the user of the latest period of visitor $1. Without a login, ranges is only the latest period.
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

// popupsNotShown returns, newest first, the popups whose delivery period includes at and that are not yet shown to, or held out from, the user of the latest period of the visitor visitorID.
func popupsNotShown(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) ([]Popup, error) {
	// Marketers enter delivery periods in minutes, so the delivery period lasts until the end of the minute of its end time.
	// With LATERAL, PostgreSQL looks up, for each popup, only the partial indexes of the months since the start of its delivery period.
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`
		SELECT
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, coalesce(path, '') AS path, coalesce(path_match, '') AS path_match,
			coalesce(ios_screen, '') AS ios_screen, coalesce(android_screen, '') AS android_screen,
			starts_at, ends_at, registered_at, behavior_match, holdout_percent,
			coalesce(conversion_event_name, '') AS conversion_event_name, coalesce(conversion_window_days, 0) AS conversion_window_days,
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
				WHERE name IN ('popup_impression', 'popup_holdout') AND visitor_id = ranges.visitor_id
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

// sessionStart returns the occurrence time of the first event of the session that includes the event that the user of the latest period of the visitor visitorID caused at at.
// Sessions are split on the timeline of the events of all of the user's periods combined.
func sessionStart(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) (time.Time, error) {
	// Every gap between the events within the preceding 30 minutes is shorter than 30 minutes, so this query jumps at once to the oldest of those events.
	// The number of jumps depends on the length of the session, not on the number of events.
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

// countEvents counts, newest first and up to limit, the name events that the user of the latest period of the visitor visitorID caused from from to to.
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

// pageViewAt is the URL path and occurrence time of one page view.
type pageViewAt struct {
	path       string
	occurredAt time.Time
}

// pageViewsBetween returns, newest first and up to limit, the page views of the user of the latest period of the visitor visitorID from from to to.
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
		// collect also records events with unparsable URLs, so pageViewsBetween returns an empty path for such events.
		if u, err := url.Parse(rawURL); err == nil {
			v.path = u.Path
		}
		return v, nil
	})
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

// assignGroup stores holdout as the group of the user of the latest period of the visitor visitorID for the popup popupID, unless the user has one,
// and returns the user's group. Concurrent calls for the same user return the group stored first.
func assignGroup(ctx context.Context, pool *pgxpool.Pool, visitorID, popupID string, holdout bool) (bool, error) {
	// The key is 'u:' and the user ID, or 'v:' and the visitor ID while the user is not logged in.
	var key string
	err := pool.QueryRow(ctx, `
		WITH user_key AS (
			SELECT coalesce(
				(SELECT 'u:' || user_id FROM user_periods WHERE visitor_id = $1 ORDER BY started_at DESC LIMIT 1),
				'v:' || $1
			) AS key
		), inserted AS (
			INSERT INTO popup_assignments (popup_id, user_key, holdout, assigned_at)
			SELECT $2, key, $3, now() FROM user_key
			ON CONFLICT DO NOTHING
		)
		SELECT key FROM user_key`, visitorID, popupID, holdout).Scan(&key)
	if err != nil {
		return false, err
	}
	// A new statement sees the row of a concurrent call, which the insert waited for.
	var stored bool
	err = pool.QueryRow(ctx, `SELECT holdout FROM popup_assignments WHERE popup_id = $1 AND user_key = $2`, popupID, key).Scan(&stored)
	return stored, err
}

// groupCount is the number of users of a group who matched the delivery conditions and the number of them who converted.
type groupCount struct {
	users     int
	converted int
}

// rate returns the conversion rate of a group with users.
func (c groupCount) rate() float64 {
	return float64(c.converted) / float64(c.users)
}

// exposedUser is a user who matched the delivery conditions of a popup.
type exposedUser struct {
	// holdout is whether the user is in the control group.
	holdout bool
	// converted is whether the user caused the conversion event within the conversion window.
	converted bool
}

// listExposedUsers returns the users who matched the delivery conditions of p, in the order in which they matched them,
// with whether each caused p's conversion event within p.ConversionWindowDays after.
// A user is a user ID, or a visitor ID's period without a login, and counts from the user's earliest popup_impression or popup_holdout.
func listExposedUsers(ctx context.Context, pool *pgxpool.Pool, p Popup) ([]exposedUser, error) {
	rows, err := pool.Query(ctx, `
		WITH exposures AS (
			SELECT
				e.name = 'popup_holdout' AS holdout, e.occurred_at, e.visitor_id,
				period.user_id, coalesce(period.started_at, '-infinity') AS started_at, period.ended_at
			FROM events AS e
			LEFT JOIN LATERAL (
				SELECT user_id, started_at, ended_at
				FROM user_periods
				WHERE visitor_id = e.visitor_id AND started_at <= e.occurred_at
				ORDER BY started_at DESC
				LIMIT 1
			) AS period ON true
			WHERE e.name IN ('popup_impression', 'popup_holdout') AND e.params ->> 'popup_id' = $1 AND e.occurred_at >= $2
		),
		users AS (
			SELECT DISTINCT ON (user_id, anonymous_visitor_id, anonymous_started_at) *
			FROM (
				SELECT
					*,
					CASE WHEN user_id IS NULL THEN visitor_id END AS anonymous_visitor_id,
					CASE WHEN user_id IS NULL THEN started_at END AS anonymous_started_at
				FROM exposures
			) AS keyed
			ORDER BY user_id, anonymous_visitor_id, anonymous_started_at, occurred_at
		)
		SELECT holdout, converted
		FROM users, LATERAL (
			SELECT EXISTS (
				SELECT
				FROM (
					SELECT visitor_id, started_at, ended_at FROM user_periods WHERE user_id = users.user_id
					UNION ALL
					SELECT users.visitor_id, users.started_at, users.ended_at WHERE users.user_id IS NULL
				) AS ranges, LATERAL (
					SELECT
					FROM events
					WHERE visitor_id = ranges.visitor_id AND name = $3
						AND occurred_at >= greatest(users.occurred_at, ranges.started_at)
						AND occurred_at < users.occurred_at + $4 * interval '24 hours'
						AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
					LIMIT 1
				) AS conversion
			) AS converted
		) AS result
		ORDER BY users.occurred_at`, p.ID, p.StartsAt, p.ConversionEventName, p.ConversionWindowDays)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (exposedUser, error) {
		var u exposedUser
		err := row.Scan(&u.holdout, &u.converted)
		return u, err
	})
}
