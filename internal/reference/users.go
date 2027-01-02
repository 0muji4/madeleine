package reference

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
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
// If the request specifies a visitor ID or a user ID, it returns only the users with that ID.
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
	filter := record.UserFilter{
		// The first day can start before oldest. Read from oldest, so that the list does not change when old monthly tables are dropped.
		Start:     laterOf(start, oldest),
		End:       last.AddDate(0, 0, 1),
		VisitorID: strings.TrimSpace(q.Get("visitor_id")),
		UserID:    strings.TrimSpace(q.Get("user_id")),
	}
	users, err := record.ListUsers(r.Context(), p.pool, filter, q.Get("after"), pageSize+1)
	if err == nil && len(users) == 0 {
		var field, message string
		if field, message, err = p.unknownID(r.Context(), filter, oldest); field != "" {
			api.WriteInvalid(w, field, message)
			return
		}
	}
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
			q.Set("from", from)
			q.Set("to", to)
			q.Set("after", users[i-1].VisitorID)
			list.Next = q.Encode()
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

// unknownID returns the field with an ID that no user has, and a message that says so. The field is empty if there is none.
func (p *Pages) unknownID(ctx context.Context, filter record.UserFilter, oldest time.Time) (field, message string, err error) {
	if filter.VisitorID != "" {
		has, err := record.HasVisitor(ctx, p.pool, filter.VisitorID, oldest)
		if err != nil {
			return "", "", err
		}
		if !has {
			return "visitor_id", fmt.Sprintf("No events in the past %d months have this visitor ID.", retention.Months), nil
		}
	}
	if filter.UserID != "" {
		has, err := record.HasUser(ctx, p.pool, filter.UserID)
		if err != nil {
			return "", "", err
		}
		if !has {
			return "user_id", "No user has this user ID.", nil
		}
	}
	return "", "", nil
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
