package reference

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/retention"
)

const pageSize = 100

// visitorList is a page of the visitors with events in a period.
type visitorList struct {
	VisitorIDs []string `json:"visitor_ids"`
	// Next is the query of the next page. It is empty on the last page.
	Next string `json:"next"`
}

// Visitors returns the visitors with events in the specified period.
func (p *Pages) Visitors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	start, err := time.ParseInLocation(time.DateOnly, from, p.location)
	if err != nil {
		api.WriteInvalid(w, "from", "Enter a date.")
		return
	}
	last, err := time.ParseInLocation(time.DateOnly, to, p.location)
	if err != nil {
		api.WriteInvalid(w, "to", "Enter a date.")
		return
	}
	if last.Before(start) {
		api.WriteInvalid(w, "to", "The last day is before the first day.")
		return
	}
	oldest := retention.Oldest(p.now())
	y, m, d := oldest.In(p.location).Date()
	if firstDay := time.Date(y, m, d, 0, 0, 0, 0, p.location); start.Before(firstDay) {
		api.WriteInvalid(w, "from", fmt.Sprintf("This page shows the events of the past %d months. Enter %s or later.", retention.Months, firstDay.Format(time.DateOnly)))
		return
	}
	// The first day can start before oldest. Read from oldest, so that the list does not change when old monthly tables are dropped.
	ids, more, err := listVisitors(r.Context(), p.pool, laterOf(start, oldest), last.AddDate(0, 0, 1), q.Get("after"))
	if err != nil {
		log.Printf("reference: listing visitors: %v", err)
		http.Error(w, "listing visitors failed", http.StatusInternalServerError)
		return
	}
	list := visitorList{VisitorIDs: ids}
	if more {
		list.Next = url.Values{"from": {from}, "to": {to}, "after": {ids[len(ids)-1]}}.Encode()
	}
	api.WriteJSON(w, http.StatusOK, list)
}

// listVisitors returns, in order, up to pageSize visitor IDs after after among the visitors with events at or after start and before end.
// more is true when there are more visitor IDs after them.
func listVisitors(ctx context.Context, pool *pgxpool.Pool, start, end time.Time, after string) (ids []string, more bool, err error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT visitor_id FROM events
		WHERE occurred_at >= $1 AND occurred_at < $2 AND visitor_id > $3
		ORDER BY visitor_id
		LIMIT $4`, start, end, after, pageSize+1)
	if err != nil {
		return nil, false, err
	}
	ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, err
	}
	if len(ids) > pageSize {
		return ids[:pageSize], true, nil
	}
	return ids, false, nil
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
