package record

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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

// User is the user of the latest period of a visitor.
type User struct {
	// Key is u: and the user ID while logged in, and v: and the visitor ID otherwise.
	Key string
	// FirstUsedAt is nil if the delivery server has no event of the user.
	FirstUsedAt *time.Time
	// LastShownAt is, by popup ID, the last time each popup was shown to, or held out from, the user. It has no other popups.
	LastShownAt map[string]time.Time
}

// FindUser returns the user of the latest period of the visitor visitorID, with LastShownAt of the popups with the IDs popupIDs.
func FindUser(ctx context.Context, pool *pgxpool.Pool, visitorID string, popupIDs []string) (User, error) {
	var u User
	var lastShownAts []*time.Time
	err := pool.QueryRow(ctx, `
		WITH`+userRanges+`
		SELECT
			coalesce((SELECT 'u:' || user_id FROM latest), 'v:' || $1),
			(
				-- The first period of a visitor ID starts at -infinity and begins at the visitor's first use. Every other period begins at its start.
				SELECT min(CASE WHEN ranges.started_at = '-infinity' THEN f.first_used_at ELSE ranges.started_at END)
				FROM ranges LEFT JOIN visitor_first_uses AS f USING (visitor_id)
			),
			ARRAY(
				SELECT (
					SELECT max(last_in_range.shown_at)
					FROM ranges, LATERAL (
						SELECT shown_at
						FROM shown_popups
						WHERE visitor_id = ranges.visitor_id AND popup_id = input.popup_id
							AND shown_at >= ranges.started_at
							AND (ranges.ended_at IS NULL OR shown_at < ranges.ended_at)
						ORDER BY shown_at DESC
						LIMIT 1
					) AS last_in_range
				)
				FROM unnest($2::text[]) WITH ORDINALITY AS input (popup_id, position)
				ORDER BY position
			)`, visitorID, popupIDs).Scan(&u.Key, &u.FirstUsedAt, &lastShownAts)
	if err != nil {
		return User{}, err
	}
	u.LastShownAt = map[string]time.Time{}
	for i, at := range lastShownAts {
		if at != nil {
			u.LastShownAt[popupIDs[i]] = *at
		}
	}
	return u, nil
}

// UserProperties returns the values, each a string, a float64 or a time.Time, of the user properties of the user whose key is userKey, by name.
func UserProperties(ctx context.Context, pool *pgxpool.Pool, userKey string) (map[string]any, error) {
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

// ListUserPropertyNames returns the names of the user properties that the delivery server accepted, in order of name.
func ListUserPropertyNames(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT name FROM user_property_names ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SessionStart returns the occurrence time of the first event of the session that includes the event that the user of the latest period of the visitor visitorID caused at at.
// Sessions are split on the timeline of the events of all of the user's periods combined.
func SessionStart(ctx context.Context, pool *pgxpool.Pool, visitorID string, at time.Time) (time.Time, error) {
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

// CountEvents counts, newest first and up to limit, the name events that the user of the latest period of the visitor visitorID caused from from to to.
func CountEvents(ctx context.Context, pool *pgxpool.Pool, visitorID, name string, from, to time.Time, limit int) (int, error) {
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

// ParameterCondition is a condition on the value of an event parameter.
type ParameterCondition struct {
	Name string
	// Comparison is "in", "not_in", "no_value", "is" or a key of numberOperators.
	Comparison string
	// StringValues and IncludesNoValue are the list of "in" and "not_in".
	StringValues    []string
	IncludesNoValue bool
	// Number is the value that the comparisons in numberOperators compare with, and Bool is that of "is".
	Number *float64
	Bool   *bool
}

// numberOperators are the SQL operators of the comparisons of numbers.
var numberOperators = map[string]string{"at_least": ">=", "at_most": "<=", "greater_than": ">", "less_than": "<"}

// CountMatchingEvents counts, up to limit, the name events that meet all of conditions
// among the newest readLimit such events that the user of the latest period of the visitor visitorID caused from from to to.
func CountMatchingEvents(ctx context.Context, pool *pgxpool.Pool, visitorID, name string, conditions []ParameterCondition, from, to time.Time, readLimit, limit int) (int, error) {
	args := []any{visitorID, name, from, to, readLimit, limit}
	filters := make([]string, len(conditions))
	for i, c := range conditions {
		args = append(args, c.Name)
		value := fmt.Sprintf("params -> $%d::text", len(args))
		switch c.Comparison {
		case "in", "not_in":
			args = append(args, c.StringValues, c.IncludesNoValue)
			filters[i] = fmt.Sprintf("CASE WHEN %s IS NULL THEN $%d ELSE jsonb_typeof(%[1]s) = 'string' AND (%[1]s) #>> '{}' = ANY ($%[3]d::text[]) END", value, len(args), len(args)-1)
			if c.Comparison == "not_in" {
				filters[i] = "NOT " + filters[i]
			}
		case "no_value":
			filters[i] = value + " IS NULL"
		case "is":
			args = append(args, *c.Bool)
			filters[i] = fmt.Sprintf("%s = to_jsonb($%d::boolean)", value, len(args))
		default:
			args = append(args, c.Number)
			// The cast of a value that is not a number fails, so the CASE casts only numbers. A NULL result does not match.
			filters[i] = fmt.Sprintf("CASE WHEN jsonb_typeof(%s) = 'number' THEN (%[1]s)::float8 %s $%d END", value, numberOperators[c.Comparison], len(args))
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

// PageView is the URL path and occurrence time of one page view.
type PageView struct {
	Path       string
	OccurredAt time.Time
}

// ListPageViews returns, newest first and up to limit, the page views of the user of the latest period of the visitor visitorID from from to to.
func ListPageViews(ctx context.Context, pool *pgxpool.Pool, visitorID string, from, to time.Time, limit int) ([]PageView, error) {
	rows, err := pool.Query(ctx, `
		WITH`+userRanges+`
		SELECT url, occurred_at
		FROM ranges, LATERAL (
			SELECT url, occurred_at
			FROM events
			WHERE visitor_id = ranges.visitor_id AND name = 'page_view'
				AND occurred_at BETWEEN greatest($2, ranges.started_at) AND $3
				AND (ranges.ended_at IS NULL OR occurred_at < ranges.ended_at)
			ORDER BY occurred_at DESC
			LIMIT $4
		) AS newest_in_range
		ORDER BY occurred_at DESC
		LIMIT $4`, visitorID, from, to, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PageView, error) {
		var rawURL string
		var v PageView
		if err := row.Scan(&rawURL, &v.OccurredAt); err != nil {
			return PageView{}, err
		}
		// collect also records events with unparsable URLs, so ListPageViews returns an empty path for such events.
		if u, err := url.Parse(rawURL); err == nil {
			v.Path = u.Path
		}
		return v, nil
	})
}
