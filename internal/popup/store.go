package popup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

var errNotFound = errors.New("not found")

// popupColumns selects the columns of popups as the fields of Popup.
const popupColumns = `
			popup_id::text AS popup_id, headline, body,
			coalesce(encode(image_hash, 'hex'), '') AS image_hash, coalesce(image_url, '') AS image_url,
			button_label, button_url, coalesce(path, '') AS path, coalesce(path_match, '') AS path_match,
			coalesce(ios_screen, '') AS ios_screen, coalesce(android_screen, '') AS android_screen,
			starts_at, ends_at, registered_at, behavior_match, holdout_percent,
			coalesce(conversion_event_name, '') AS conversion_event_name, coalesce(conversion_window_days, 0) AS conversion_window_days,
			coalesce(redisplay_days, 0) AS redisplay_days, priority, first_used_from, first_used_before, languages, countries,
			array_to_string(app_version_from, '.') AS app_version_from, array_to_string(app_version_before, '.') AS app_version_before,
			(
				SELECT json_agg(to_jsonb(c) || jsonb_build_object('parameter_conditions', (
					SELECT json_agg(pc ORDER BY pc.ordinal)
					FROM popup_behavior_parameter_conditions AS pc
					WHERE pc.popup_id = c.popup_id AND pc.condition_ordinal = c.ordinal
				)) ORDER BY c.ordinal)
				FROM popup_behavior_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS behavior_conditions,
			(
				SELECT json_agg(c ORDER BY c.ordinal)
				FROM popup_user_property_conditions AS c
				WHERE c.popup_id = popups.popup_id
			) AS user_property_conditions`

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
				conversion_event_name, conversion_window_days, first_used_from, first_used_before, languages, app_version_from, app_version_before,
				countries, redisplay_days, priority
			)
			VALUES (
				gen_random_uuid(), $1, $2, decode(nullif($3, ''), 'hex'), nullif($4, ''), $5, $6,
				nullif($7, ''), nullif($8, ''), nullif($9, ''), nullif($10, ''), $11, $12, now(), $13, $14, nullif($15, ''), nullif($16, 0),
				$17, $18, $19, $20, $21, $22, nullif($23, 0), $24
			)
			RETURNING popup_id::text`,
			p.Headline, p.Body, p.ImageHash, p.ImageURL, p.ButtonLabel, p.ButtonURL,
			p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt, p.BehaviorMatch, p.HoldoutPercent,
			p.ConversionEventName, p.ConversionWindowDays, p.FirstUsedFrom, p.FirstUsedBefore, p.Languages, p.AppVersionFrom, p.AppVersionBefore,
			p.Countries, p.RedisplayDays, p.Priority).Scan(&id)
		if err != nil {
			return err
		}
		if err := insertBehaviorConditions(ctx, tx, id, p.BehaviorConditions); err != nil {
			return err
		}
		return insertUserPropertyConditions(ctx, tx, id, p.UserPropertyConditions)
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
				behavior_match = $14, holdout_percent = $15, conversion_event_name = nullif($16, ''), conversion_window_days = nullif($17, 0),
				first_used_from = $18, first_used_before = $19, languages = $20, app_version_from = $21, app_version_before = $22,
				countries = $23, redisplay_days = nullif($24, 0), priority = $25
			WHERE popup_id = $1`,
			p.ID, p.Headline, p.Body, p.ImageHash, p.ImageURL,
			p.ButtonLabel, p.ButtonURL, p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen, p.StartsAt, p.EndsAt, p.BehaviorMatch, p.HoldoutPercent,
			p.ConversionEventName, p.ConversionWindowDays, p.FirstUsedFrom, p.FirstUsedBefore, p.Languages, p.AppVersionFrom, p.AppVersionBefore,
			p.Countries, p.RedisplayDays, p.Priority)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM popup_behavior_conditions WHERE popup_id = $1`, p.ID); err != nil {
			return err
		}
		if err := insertBehaviorConditions(ctx, tx, p.ID, p.BehaviorConditions); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM popup_user_property_conditions WHERE popup_id = $1`, p.ID); err != nil {
			return err
		}
		return insertUserPropertyConditions(ctx, tx, p.ID, p.UserPropertyConditions)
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
		for j, pc := range c.ParameterConditions {
			var number *float64
			if pc.Comparison != "in" && pc.Comparison != "is" {
				number = &pc.Number
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO popup_behavior_parameter_conditions (popup_id, condition_ordinal, ordinal, name, comparison, string_values, number, bool)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				popupID, i+1, j+1, pc.Name, pc.Comparison, pc.StringValues, number, pc.Bool)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// insertUserPropertyConditions stores conditions, in order, as the user property conditions of the popup whose ID is popupID.
func insertUserPropertyConditions(ctx context.Context, tx pgx.Tx, popupID string, conditions []UserPropertyCondition) error {
	for i, c := range conditions {
		var number *float64
		if c.Comparison != "in" {
			number = &c.Number
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO popup_user_property_conditions (popup_id, ordinal, name, comparison, string_values, number)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			popupID, i+1, c.Name, c.Comparison, c.StringValues, number)
		if err != nil {
			return err
		}
	}
	return nil
}

// listUserPropertyNames returns the names of the user properties that the delivery server accepted, in order of name.
func listUserPropertyNames(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT name FROM user_property_names ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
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

// popupsNotShown returns, highest priority first and newest first among the same priority, the popups whose delivery period includes at, whose language, app version and country conditions client meets,
// and that are not yet shown to, or held out from, the user of the latest period of the visitor visitorID, and whose other conditions on users that user meets.
// A popup with RedisplayDays counts only the displays and holdouts within RedisplayDays × 24 hours before at.
// It also returns the key of that user: u: and the user ID while logged in, and v: and the visitor ID otherwise.
func popupsNotShown(ctx context.Context, pool *pgxpool.Pool, visitorID string, client collect.Client, at time.Time) ([]Popup, string, error) {
	// A version such as 3.2.0-beta meets no range, because the app may or may not include the features of a given version.
	var version *Version
	if v, ok := ParseVersion(client.AppVersion); ok {
		version = &v
	}
	// Marketers enter delivery periods in minutes, so the delivery period lasts until the end of the minute of its end time.
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`,
		user_key AS (
			SELECT coalesce((SELECT 'u:' || user_id FROM latest), 'v:' || $1) AS key
		),
		first_use AS (
			-- The first period of a visitor ID starts at -infinity and begins at the visitor's first use. Every other period begins at its start.
			SELECT min(CASE WHEN ranges.started_at = '-infinity' THEN f.first_used_at ELSE ranges.started_at END) AS first_used_at
			FROM ranges LEFT JOIN visitor_first_uses AS f USING (visitor_id)
		)
		SELECT`+popupColumns+`,
			(SELECT key FROM user_key) AS user_key
		FROM popups
		LEFT JOIN LATERAL (
			SELECT true AS shown
			FROM ranges, LATERAL (
				SELECT
				FROM shown_popups
				WHERE visitor_id = ranges.visitor_id AND popup_id = popups.popup_id::text
					AND shown_at >= greatest(popups.starts_at, ranges.started_at)
					AND (popups.redisplay_days IS NULL OR shown_at > $2::timestamptz - popups.redisplay_days * interval '24 hours')
					AND (ranges.ended_at IS NULL OR shown_at < ranges.ended_at)
				LIMIT 1
			) AS impression
			LIMIT 1
		) AS impression ON true
		WHERE starts_at <= $2 AND $2 < ends_at + interval '1 minute' AND impression.shown IS NULL
			AND (first_used_from IS NULL OR (SELECT first_used_at FROM first_use) >= first_used_from)
			AND (first_used_before IS NULL OR (SELECT first_used_at FROM first_use) < first_used_before)
			-- A registered language matches the same language and the language with any region or other subtag, such as ja and ja-JP.
			AND (languages IS NULL OR EXISTS (SELECT FROM unnest(languages) AS l WHERE l = $3 OR starts_with($3, l || '-')))
			-- The website has no app version.
			AND ($4 OR ((app_version_from IS NULL OR $5::int[] >= app_version_from) AND (app_version_before IS NULL OR $5::int[] < app_version_before)))
			-- A request whose country was not found has an empty country, which matches no list.
			AND (countries IS NULL OR $6 = ANY (countries))
			-- A condition on a user property that the user has no value of, or a value of the other kind, does not match.
			AND NOT EXISTS (
				SELECT
				FROM popup_user_property_conditions AS c
				LEFT JOIN user_properties AS p ON p.user_key = (SELECT key FROM user_key) AND p.name = c.name
				WHERE c.popup_id = popups.popup_id AND NOT coalesce(CASE c.comparison
					WHEN 'in' THEN p.string_value = ANY (c.string_values)
					WHEN 'at_least' THEN p.number_value >= c.number
					WHEN 'at_most' THEN p.number_value <= c.number
					WHEN 'greater_than' THEN p.number_value > c.number
					WHEN 'less_than' THEN p.number_value < c.number
				END, false)
			)
		ORDER BY priority DESC, registered_at DESC, popup_id`, visitorID, at, strings.ToLower(client.Language), client.Platform == madeleinev1.Platform_PLATFORM_UNSPECIFIED, version, client.Country)
	if err != nil {
		return nil, "", err
	}
	// Every row has the key of the same user.
	type popupForUser struct {
		Popup
		UserKey string `db:"user_key"`
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[popupForUser])
	if err != nil {
		return nil, "", err
	}
	popups := make([]Popup, len(found))
	var userKey string
	for i, f := range found {
		popups[i], userKey = f.Popup, f.UserKey
	}
	return popups, userKey, nil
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

// numberOperators are the SQL operators of the comparisons of numbers in parameter conditions.
var numberOperators = map[string]string{"at_least": ">=", "at_most": "<=", "greater_than": ">", "less_than": "<"}

// countMatchingEvents counts, up to c.Times, the c.EventName events that meet all of c's parameter conditions
// among the newest readLimit such events that the user of the latest period of the visitor visitorID caused from from to to.
func countMatchingEvents(ctx context.Context, pool *pgxpool.Pool, visitorID string, c BehaviorCondition, from, to time.Time, readLimit int) (int, error) {
	args := []any{visitorID, c.EventName, from, to, readLimit, c.Times}
	filters := make([]string, len(c.ParameterConditions))
	for i, pc := range c.ParameterConditions {
		args = append(args, pc.Name)
		value := fmt.Sprintf("params -> $%d::text", len(args))
		switch pc.Comparison {
		case "in":
			args = append(args, pc.StringValues)
			filters[i] = fmt.Sprintf("jsonb_typeof(%s) = 'string' AND (%[1]s) #>> '{}' = ANY ($%d::text[])", value, len(args))
		case "is":
			args = append(args, *pc.Bool)
			filters[i] = fmt.Sprintf("%s = to_jsonb($%d::boolean)", value, len(args))
		default:
			args = append(args, pc.Number)
			// The cast of a value that is not a number fails, so the CASE casts only numbers. A NULL result does not match.
			filters[i] = fmt.Sprintf("CASE WHEN jsonb_typeof(%s) = 'number' THEN (%[1]s)::float8 %s $%d END", value, numberOperators[pc.Comparison], len(args))
		}
	}
	var count int
	err := pool.QueryRow(ctx, `
		WITH`+userRanges+`
		SELECT count(*)
		FROM (
			SELECT
			FROM (
				SELECT params, occurred_at
				FROM ranges, LATERAL (
					SELECT params, occurred_at
					FROM events
					WHERE visitor_id = ranges.visitor_id AND name = $2
						AND occurred_at BETWEEN greatest($3, ranges.started_at) AND $4
						AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
					ORDER BY occurred_at DESC
					LIMIT $5
				) AS newest_in_range
				ORDER BY occurred_at DESC
				LIMIT $5
			) AS newest
			WHERE `+strings.Join(filters, " AND ")+`
			LIMIT $6
		) AS matching`, args...).Scan(&count)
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

// exposedUsersSQL starts a query with the users who matched the delivery conditions of the popup $1 at or after $2 and before $3,
// each from the earliest time they matched them, and with all_events, which has the events of the monthly tables and of the exported files.
const exposedUsersSQL = `
		WITH all_events AS NOT MATERIALIZED (
			SELECT visitor_id, name, params, occurred_at FROM events
			UNION ALL
			SELECT visitor_id, name, params, occurred_at FROM exported_events
		),
		exposures AS (
			SELECT
				e.name = 'popup_holdout' AS holdout, e.occurred_at, e.visitor_id,
				period.user_id, coalesce(period.started_at, '-infinity') AS started_at, period.ended_at
			FROM all_events AS e
			LEFT JOIN LATERAL (
				SELECT user_id, started_at, ended_at
				FROM user_periods
				WHERE visitor_id = e.visitor_id AND started_at <= e.occurred_at
				ORDER BY started_at DESC
				LIMIT 1
			) AS period ON true
			WHERE e.name IN ('popup_impression', 'popup_holdout') AND e.params ->> 'popup_id' = $1
				AND e.occurred_at >= $2 AND e.occurred_at < $3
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
		)`

// conversionWindowsSQL selects, for a row of users in a query with exposedUsersSQL, the visitor IDs of the user
// and the times from starts_at up to just before ends_at in which their conversion events count. $4 is the days of the conversion window.
const conversionWindowsSQL = `
			SELECT
				visitor_id,
				greatest(users.occurred_at, started_at) AS starts_at,
				least(users.occurred_at + $4 * interval '24 hours', ended_at) AS ends_at
			FROM (
				SELECT visitor_id, started_at, ended_at FROM user_periods WHERE user_id = users.user_id
				UNION ALL
				SELECT users.visitor_id, users.started_at, users.ended_at WHERE users.user_id IS NULL
			) AS periods`

// queryExposedUsers returns the users of Pages.listExposedUsers from events and exported_events.
func queryExposedUsers(ctx context.Context, tx pgx.Tx, p Popup) ([]exposedUser, error) {
	rows, err := tx.Query(ctx, exposedUsersSQL+`
		SELECT holdout, converted
		FROM users, LATERAL (
			SELECT EXISTS (
				SELECT
				FROM (`+conversionWindowsSQL+`) AS windows, LATERAL (
					SELECT
					FROM all_events
					WHERE visitor_id = windows.visitor_id AND name = $5
						AND occurred_at >= windows.starts_at AND occurred_at < windows.ends_at
					LIMIT 1
				) AS conversion
			) AS converted
		) AS result
		ORDER BY users.occurred_at`, p.ID, p.StartsAt, p.deliveryEnd(), p.ConversionWindowDays, p.ConversionEventName)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (exposedUser, error) {
		var u exposedUser
		err := row.Scan(&u.holdout, &u.converted)
		return u, err
	})
}
