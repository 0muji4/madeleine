package popup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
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

// listUserPropertyNames returns the names of the user properties that the delivery server accepted, in order of name.
func listUserPropertyNames(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT name FROM user_property_names ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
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

// candidateUser is the user of the latest period of a visitor, to whom popups may be shown.
type candidateUser struct {
	// Key is u: and the user ID while logged in, and v: and the visitor ID otherwise.
	Key string `db:"user_key"`
	// FirstUsedAt is nil if the delivery server has no event of the user.
	FirstUsedAt *time.Time `db:"first_used_at"`
}

// popupsNotShown returns, highest priority first and newest first among the same priority, the popups whose delivery period includes at
// and that are not yet shown to, or held out from, the user of the latest period of the visitor visitorID.
// A popup with RedisplayDays counts only the displays and holdouts within RedisplayDays × 24 hours before at.
// It also returns that user, unless there is no such popup.
func popupsNotShown(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) ([]Popup, candidateUser, error) {
	// Marketers enter delivery periods in minutes, so the delivery period lasts until the end of the minute of its end time.
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`
		SELECT`+popupColumns+`,
			coalesce((SELECT 'u:' || user_id FROM latest), 'v:' || $1) AS user_key,
			(
				-- The first period of a visitor ID starts at -infinity and begins at the visitor's first use. Every other period begins at its start.
				SELECT min(CASE WHEN ranges.started_at = '-infinity' THEN f.first_used_at ELSE ranges.started_at END)
				FROM ranges LEFT JOIN visitor_first_uses AS f USING (visitor_id)
			) AS first_used_at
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
		ORDER BY priority DESC, registered_at DESC, popup_id`, visitorID, at)
	if err != nil {
		return nil, candidateUser{}, err
	}
	type popupForUser struct {
		Popup
		candidateUser
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[popupForUser])
	if err != nil {
		return nil, candidateUser{}, err
	}
	popups := make([]Popup, len(found))
	// Every row has the same user.
	var u candidateUser
	for i, f := range found {
		popups[i], u = f.Popup, f.candidateUser
	}
	return popups, u, nil
}

// userProperties returns the values, each a string, a float64 or a time.Time, of the user properties of the user whose key is userKey, by name.
func userProperties(ctx context.Context, pool *pgxpool.Pool, userKey string) (map[string]any, error) {
	rows, err := pool.Query(ctx, `
		SELECT name, string_value, number_value, time_value
		FROM user_properties
		WHERE user_key = $1`, userKey)
	if err != nil {
		return nil, err
	}
	properties := map[string]any{}
	var name string
	var stringValue *string
	var numberValue *float64
	var timeValue *time.Time
	_, err = pgx.ForEachRow(rows, []any{&name, &stringValue, &numberValue, &timeValue}, func() error {
		// A cleared property has a row without a value.
		switch {
		case stringValue != nil:
			properties[name] = *stringValue
		case numberValue != nil:
			properties[name] = *numberValue
		case timeValue != nil:
			properties[name] = *timeValue
		}
		return nil
	})
	return properties, err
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
func countMatchingEvents(ctx context.Context, pool *pgxpool.Pool, visitorID string, c Condition, from, to time.Time, readLimit int) (int, error) {
	args := []any{visitorID, c.EventName, from, to, readLimit, c.Times}
	filters := make([]string, len(c.ParameterConditions))
	for i, pc := range c.ParameterConditions {
		args = append(args, pc.Name)
		value := fmt.Sprintf("params -> $%d::text", len(args))
		switch pc.Comparison {
		case "in", "not_in":
			args = append(args, pc.StringValues, pc.IncludesNoValue)
			filters[i] = fmt.Sprintf("CASE WHEN %s IS NULL THEN $%d ELSE jsonb_typeof(%[1]s) = 'string' AND (%[1]s) #>> '{}' = ANY ($%[3]d::text[]) END", value, len(args), len(args)-1)
			if pc.Comparison == "not_in" {
				filters[i] = "NOT " + filters[i]
			}
		case "no_value":
			filters[i] = value + " IS NULL"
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
