package reference

import (
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/retention"
)

// timeLayout is the format of the times that engineers read.
const timeLayout = "2006-01-02 15:04:05"

// eventList is a page of the events of a visitor.
type eventList struct {
	Events []shownEvent `json:"events"`
	// Next is the query of the next page. It is empty on the last page.
	Next string `json:"next"`
}

type shownEvent struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Params     string `json:"params"`
	OccurredAt string `json:"occurred_at"`
	ReceivedAt string `json:"received_at"`
}

type eventRow struct {
	ID, Name, URL, Params  string
	OccurredAt, ReceivedAt time.Time
}

// Events returns the events of the visitor whose ID is id in the path.
func (p *Pages) Events(w http.ResponseWriter, r *http.Request) {
	visitorID := r.PathValue("id")
	q := r.URL.Query()
	// List the events after the last event of the previous page. On the first page, every event comes after this position.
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

	var list eventList
	if len(events) > pageSize {
		events = events[:pageSize]
		last := events[len(events)-1]
		list.Next = url.Values{
			"after_id":          {last.ID},
			"after_occurred_at": {last.OccurredAt.Format(time.RFC3339Nano)},
			"after_received_at": {last.ReceivedAt.Format(time.RFC3339Nano)},
		}.Encode()
	}
	list.Events = make([]shownEvent, len(events))
	for i, e := range events {
		list.Events[i] = shownEvent{
			ID:         e.ID,
			Name:       e.Name,
			URL:        e.URL,
			Params:     e.Params,
			OccurredAt: e.OccurredAt.In(p.location).Format(timeLayout),
			ReceivedAt: e.ReceivedAt.In(p.location).Format(timeLayout),
		}
	}
	api.WriteJSON(w, http.StatusOK, list)
}
