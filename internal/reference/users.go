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

// pageSize is the number of visitor IDs or events on a page.
const pageSize = 100

// defaultDays is the number of days, including today, in the period of a request without one.
const defaultDays = 7

// userList is a page of the users with events in a period.
type userList struct {
	// From and To are the first and the last day of the period.
	From  string      `json:"from"`
	To    string      `json:"to"`
	Users []shownUser `json:"users"`
	// Next is the query of the next page. It is empty on the last page.
	Next string `json:"next"`
}

type shownUser struct {
	VisitorID string `json:"visitor_id"`
	// UserID is empty while no user is logged in.
	UserID string `json:"user_id"`
	// Events is the number of events of the user with VisitorID in the period.
	Events int `json:"events"`
	// LastEventAt is the time of the last of them.
	LastEventAt string `json:"last_event_at"`
}

// Users returns the users with events in the specified period, or in the last defaultDays days if the request specifies none.
func (p *Pages) Users(w http.ResponseWriter, r *http.Request) {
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
	users, err := record.ListUsers(r.Context(), p.pool, laterOf(start, oldest), last.AddDate(0, 0, 1), q.Get("after"), pageSize+1)
	if err != nil {
		log.Printf("reference: listing users: %v", err)
		http.Error(w, "listing users failed", http.StatusInternalServerError)
		return
	}

	list := userList{From: from, To: to, Users: []shownUser{}}
	visitorIDs := 0
	for i, u := range users {
		if i == 0 || u.VisitorID != users[i-1].VisitorID {
			visitorIDs++
		}
		if visitorIDs > pageSize {
			list.Next = url.Values{"from": {from}, "to": {to}, "after": {users[i-1].VisitorID}}.Encode()
			break
		}
		list.Users = append(list.Users, shownUser{
			VisitorID:   u.VisitorID,
			UserID:      u.UserID,
			Events:      u.Events,
			LastEventAt: u.LastOccurredAt.In(p.location).Format(timeLayout),
		})
	}
	api.WriteJSON(w, http.StatusOK, list)
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
