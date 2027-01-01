package reference

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/record"
	"github.com/0muji4/madeleine/internal/retention"
)

// timeLayout is the format of the times that engineers read.
const timeLayout = "2006-01-02 15:04:05"

// eventList is a page of the events of a user or a visitor.
type eventList struct {
	Events []shownEvent `json:"events"`
	// Next is the query of the next page. It is empty on the last page.
	Next string `json:"next"`
}

type shownEvent struct {
	ID        string `json:"id"`
	VisitorID string `json:"visitor_id"`
	// UserID is empty while no user was logged in.
	UserID     string `json:"user_id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Params     string `json:"params"`
	OccurredAt string `json:"occurred_at"`
	ReceivedAt string `json:"received_at"`
}

// UserEvents returns the events of the user whose user ID is id in the path.
func (p *Pages) UserEvents(w http.ResponseWriter, r *http.Request) {
	has, err := record.HasUser(r.Context(), p.pool, r.PathValue("id"))
	if err != nil {
		log.Printf("reference: finding a user: %v", err)
		http.Error(w, "finding the user failed", http.StatusInternalServerError)
		return
	}
	if !has {
		api.WriteInvalid(w, "id", "No user has this user ID.")
		return
	}
	p.writeEvents(w, r, record.ListUserEvents)
}

// VisitorEvents returns the events of the visitor whose ID is id in the path.
func (p *Pages) VisitorEvents(w http.ResponseWriter, r *http.Request) {
	p.writeEvents(w, r, record.ListVisitorEvents)
}

// writeEvents writes the page of the events that list returns for id in the path.
func (p *Pages) writeEvents(w http.ResponseWriter, r *http.Request, list func(ctx context.Context, pool *pgxpool.Pool, id string, oldest time.Time, before record.Event, limit int) ([]record.Event, error)) {
	q := r.URL.Query()
	// List the events before the last event of the previous page. Every event comes before the position of the first page, because an event occurs at most collect.MaxAhead after its reception.
	before := record.Event{ID: "00000000-0000-0000-0000-000000000000", OccurredAt: p.now().Add(collect.MaxAhead)}
	if q.Has("before_id") {
		var err1, err2 error
		before.ID = q.Get("before_id")
		before.OccurredAt, err1 = time.Parse(time.RFC3339Nano, q.Get("before_occurred_at"))
		before.ReceivedAt, err2 = time.Parse(time.RFC3339Nano, q.Get("before_received_at"))
		if err1 != nil || err2 != nil {
			http.Error(w, "before_occurred_at or before_received_at is not a time", http.StatusBadRequest)
			return
		}
	}

	events, err := list(r.Context(), p.pool, r.PathValue("id"), retention.Oldest(p.now()), before, pageSize+1)
	if err != nil {
		log.Printf("reference: listing events: %v", err)
		http.Error(w, "listing events failed", http.StatusInternalServerError)
		return
	}

	var page eventList
	if len(events) > pageSize {
		events = events[:pageSize]
		last := events[len(events)-1]
		page.Next = url.Values{
			"before_id":          {last.ID},
			"before_occurred_at": {last.OccurredAt.Format(time.RFC3339Nano)},
			"before_received_at": {last.ReceivedAt.Format(time.RFC3339Nano)},
		}.Encode()
	}
	page.Events = make([]shownEvent, len(events))
	for i, e := range events {
		page.Events[i] = shownEvent{
			ID:         e.ID,
			VisitorID:  e.VisitorID,
			UserID:     e.UserID,
			Name:       e.Name,
			URL:        e.URL,
			Params:     e.Params,
			OccurredAt: e.OccurredAt.In(p.location).Format(timeLayout),
			ReceivedAt: e.ReceivedAt.In(p.location).Format(timeLayout),
		}
	}
	api.WriteJSON(w, http.StatusOK, page)
}
