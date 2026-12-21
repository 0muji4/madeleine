package reference

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/retention"
)

const pageSize = 100

var visitorsTemplate = template.Must(template.New("visitors").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Visitors</title>
<h1>Visitors</h1>
<form action="/visitors">
<label>From <input type="date" name="from" value="{{.From}}" min="{{.Min}}" required></label>
<label>To <input type="date" name="to" value="{{.To}}" min="{{.Min}}" required></label>
<button>Show</button>
</form>
{{if .Listed}}
<ul>
{{range .VisitorIDs}}<li><a href="/visitors/{{.}}">{{.}}</a></li>
{{else}}<li>No visitors had events in this period.</li>
{{end}}</ul>
{{with .Next}}<a href="{{.}}">Next {{$.PageSize}}</a>{{end}}
{{end}}
`))

type visitorsData struct {
	From, To   string
	Min        string
	Listed     bool
	VisitorIDs []string
	Next       string
	PageSize   int
}

// Visitors shows the list of visitors with events in the specified period.
func (p *Pages) Visitors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	oldest := retention.Oldest(p.now())
	y, m, d := oldest.In(p.location).Date()
	firstDay := time.Date(y, m, d, 0, 0, 0, 0, p.location)
	data := visitorsData{From: q.Get("from"), To: q.Get("to"), Min: firstDay.Format(time.DateOnly), PageSize: pageSize}
	if data.From != "" || data.To != "" {
		start, err := time.ParseInLocation(time.DateOnly, data.From, p.location)
		if err != nil {
			http.Error(w, "from is not a date", http.StatusBadRequest)
			return
		}
		last, err := time.ParseInLocation(time.DateOnly, data.To, p.location)
		if err != nil {
			http.Error(w, "to is not a date", http.StatusBadRequest)
			return
		}
		if last.Before(start) {
			http.Error(w, "to is before from", http.StatusBadRequest)
			return
		}
		if start.Before(firstDay) {
			http.Error(w, fmt.Sprintf("from is more than %d months ago", retention.Months), http.StatusBadRequest)
			return
		}
		// The first day can start before oldest. Read from oldest, so that the list does not change when old monthly tables are dropped.
		ids, more, err := listVisitors(r.Context(), p.pool, laterOf(start, oldest), last.AddDate(0, 0, 1), q.Get("after"))
		if err != nil {
			log.Printf("reference: listing visitors: %v", err)
			http.Error(w, "listing visitors failed", http.StatusInternalServerError)
			return
		}
		data.Listed, data.VisitorIDs = true, ids
		if more {
			next := url.Values{"from": {data.From}, "to": {data.To}, "after": {ids[len(ids)-1]}}
			data.Next = "/visitors?" + next.Encode()
		}
	}
	if err := visitorsTemplate.Execute(w, data); err != nil {
		log.Printf("reference: rendering visitors: %v", err)
	}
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
