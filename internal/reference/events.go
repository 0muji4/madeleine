package reference

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/retention"
)

var eventsTemplate = template.Must(template.New("events").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>{{.VisitorID}}</title>
<h1>{{.VisitorID}}</h1>
<table>
<tr><th>Occurred at</th><th>Event name</th><th>URL</th><th>Event parameters</th><th>Received at</th></tr>
{{range .Events}}<tr><td>{{.OccurredAt.Format "2006-01-02 15:04:05"}}</td><td>{{.Name}}</td><td>{{.URL}}</td><td>{{.Params}}</td><td>{{.ReceivedAt.Format "2006-01-02 15:04:05"}}</td></tr>
{{end}}</table>
{{with .Next}}<a href="{{.}}">Next {{$.PageSize}}</a>{{end}}
`))

type eventRow struct {
	ID, Name, URL, Params  string
	OccurredAt, ReceivedAt time.Time
}

// Events shows the events of the visitor whose ID is id in the path.
func (p *Pages) Events(w http.ResponseWriter, r *http.Request) {
	visitorID := r.PathValue("id")
	q := r.URL.Query()
	// Show the events after the last event of the previous page. On the first page, every event comes after this position.
	after := eventRow{ID: "00000000-0000-0000-0000-000000000000"}
	if q.Has("after_id") {
		var err1, err2 error
		after.ID = q.Get("after_id")
		after.OccurredAt, err1 = time.Parse(time.RFC3339Nano, q.Get("after_occurred_at"))
		after.ReceivedAt, err2 = time.Parse(time.RFC3339Nano, q.Get("after_received_at"))
		if err1 != nil || err2 != nil {
			http.Error(w, "after_occurred_at or after_received_at is not a time", http.StatusBadRequest)
			return
		}
	}

	// Order events with the same occurrence and reception times by event ID too, so that no event is repeated or missing between pages.
	rows, err := p.pool.Query(r.Context(), `
		SELECT event_id::text AS id, name, url, params::text, occurred_at, received_at FROM events
		WHERE visitor_id = $1 AND (occurred_at, received_at, event_id) > ($2, $3, $4::uuid) AND occurred_at >= $5
		ORDER BY occurred_at, received_at, event_id
		LIMIT $6`, visitorID, after.OccurredAt, after.ReceivedAt, after.ID, retention.Oldest(p.now()), pageSize+1)
	if err != nil {
		log.Printf("reference: listing events: %v", err)
		http.Error(w, "listing events failed", http.StatusInternalServerError)
		return
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[eventRow])
	if err != nil {
		log.Printf("reference: listing events: %v", err)
		http.Error(w, "listing events failed", http.StatusInternalServerError)
		return
	}

	data := struct {
		VisitorID string
		Events    []eventRow
		Next      string
		PageSize  int
	}{VisitorID: visitorID, PageSize: pageSize}
	if len(events) > pageSize {
		events = events[:pageSize]
		last := events[len(events)-1]
		next := url.Values{
			"after_id":          {last.ID},
			"after_occurred_at": {last.OccurredAt.Format(time.RFC3339Nano)},
			"after_received_at": {last.ReceivedAt.Format(time.RFC3339Nano)},
		}
		data.Next = "/visitors/" + url.PathEscape(visitorID) + "?" + next.Encode()
	}
	for i := range events {
		events[i].OccurredAt = events[i].OccurredAt.In(p.location)
		events[i].ReceivedAt = events[i].ReceivedAt.In(p.location)
	}
	data.Events = events
	if err := eventsTemplate.Execute(w, data); err != nil {
		log.Printf("reference: rendering events: %v", err)
	}
}
