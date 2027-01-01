package reference

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/record"
	"github.com/0muji4/madeleine/internal/retention"
)

const pageSize = 100

// defaultDays is the number of days, including today, in the period of a request without one.
const defaultDays = 7

// visitorList is a page of the visitors with events in a period.
type visitorList struct {
	// From and To are the first and the last day of the period.
	From     string         `json:"from"`
	To       string         `json:"to"`
	Visitors []shownVisitor `json:"visitors"`
	// Next is the query of the next page. It is empty on the last page.
	Next string `json:"next"`
}

type shownVisitor struct {
	ID string `json:"id"`
	// Events is the number of events in the period.
	Events int `json:"events"`
	// LastEventAt is the time of the last event in the period.
	LastEventAt string `json:"last_event_at"`
}

// Visitors returns the visitors with events in the specified period, or in the last defaultDays days if the request specifies none.
func (p *Pages) Visitors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if !q.Has("from") && !q.Has("to") {
		today := p.now().In(p.location)
		from, to = today.AddDate(0, 0, 1-defaultDays).Format(time.DateOnly), today.Format(time.DateOnly)
	}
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
	visitors, err := record.ListVisitors(r.Context(), p.pool, laterOf(start, oldest), last.AddDate(0, 0, 1), q.Get("after"), pageSize+1)
	if err != nil {
		log.Printf("reference: listing visitors: %v", err)
		http.Error(w, "listing visitors failed", http.StatusInternalServerError)
		return
	}

	list := visitorList{From: from, To: to}
	if len(visitors) > pageSize {
		visitors = visitors[:pageSize]
		list.Next = url.Values{"from": {from}, "to": {to}, "after": {visitors[len(visitors)-1].ID}}.Encode()
	}
	list.Visitors = make([]shownVisitor, len(visitors))
	for i, v := range visitors {
		list.Visitors[i] = shownVisitor{ID: v.ID, Events: v.Events, LastEventAt: v.LastOccurredAt.In(p.location).Format(timeLayout)}
	}
	api.WriteJSON(w, http.StatusOK, list)
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
