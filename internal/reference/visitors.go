package reference

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pageSize = 100

var visitorsTemplate = template.Must(template.New("visitors").Parse(`<!DOCTYPE html>
<html lang="ja">
<meta charset="utf-8">
<title>ビジター</title>
<h1>ビジター</h1>
<form action="/visitors">
<label>開始日 <input type="date" name="from" value="{{.From}}" required></label>
<label>終了日 <input type="date" name="to" value="{{.To}}" required></label>
<button>表示</button>
</form>
{{if .Listed}}
<ul>
{{range .VisitorIDs}}<li><a href="/visitors/{{.}}">{{.}}</a></li>
{{else}}<li>この期間にイベントを発生させたビジターはいない。</li>
{{end}}</ul>
{{with .Next}}<a href="{{.}}">次の {{$.PageSize}} 件</a>{{end}}
{{end}}
`))

type visitorsData struct {
	From, To   string
	Listed     bool
	VisitorIDs []string
	Next       string
	PageSize   int
}

type visitorsHandler struct {
	pool     *pgxpool.Pool
	location *time.Location
}

func (h *visitorsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data := visitorsData{From: q.Get("from"), To: q.Get("to"), PageSize: pageSize}
	if data.From != "" || data.To != "" {
		start, err := time.ParseInLocation(time.DateOnly, data.From, h.location)
		if err != nil {
			http.Error(w, "from is not a date", http.StatusBadRequest)
			return
		}
		last, err := time.ParseInLocation(time.DateOnly, data.To, h.location)
		if err != nil {
			http.Error(w, "to is not a date", http.StatusBadRequest)
			return
		}
		if last.Before(start) {
			http.Error(w, "to is before from", http.StatusBadRequest)
			return
		}
		ids, more, err := listVisitors(r.Context(), h.pool, start, last.AddDate(0, 0, 1), q.Get("after"))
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

// listVisitors は、start 以降 end より前にイベントを発生させたビジター ID のうち、after より後のものを順に最大 pageSize 件返す。
// more は、さらに後のビジター ID があるときに true になる。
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
