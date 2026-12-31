package live

import (
	"cmp"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/api"
)

// view is what the live view page shows.
type view struct {
	// At is the time of the numbers.
	At             string        `json:"at"`
	ActiveUsers    int           `json:"active_users"`
	UsersPerMinute []minuteUsers `json:"users_per_minute"`
	Pages          []count       `json:"pages"`
	Events         []count       `json:"events"`
	Popups         []popupRow    `json:"popups"`
}

// minuteUsers is the number of active users in the minute that starts at Minute.
type minuteUsers struct {
	Minute string `json:"minute"`
	Users  int    `json:"users"`
}

type count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type popupRow struct {
	ID       string `json:"id"`
	Headline string `json:"headline"`
	PopupCounts
}

// Pages serves the values on the live view page: the numbers of active users and events in the past 30 minutes.
type Pages struct {
	aggregation *Aggregation
	pool        *pgxpool.Pool
	location    *time.Location
}

// NewPages returns the Pages that serves the numbers of aggregation. It reads the headlines of popups from pool, and returns times in location.
func NewPages(aggregation *Aggregation, pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{aggregation: aggregation, pool: pool, location: location}
}

// Show returns the values on the live view page.
func (p *Pages) Show(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(p.location)
	s := p.aggregation.Snapshot(now)
	headlines, err := listHeadlines(r.Context(), p.pool, slices.Collect(maps.Keys(s.Popups)))
	if err != nil {
		log.Printf("live: listing the headlines of popups: %v", err)
		http.Error(w, "reading the popups failed", http.StatusInternalServerError)
		return
	}
	api.WriteJSON(w, http.StatusOK, newView(s, headlines, now))
}

// newView returns what the page shows for the numbers s at now. headlines holds the headline of each popup ID.
func newView(s Snapshot, headlines map[string]string, now time.Time) view {
	v := view{
		At:          now.Format(time.TimeOnly),
		ActiveUsers: s.ActiveUsers,
		Pages:       sortedCounts(s.Pages),
		Events:      sortedCounts(s.Events),
		Popups:      popupRows(s.Popups, headlines),
	}
	for i, users := range s.UsersPerMinute {
		minute := s.FirstMinute.Add(time.Duration(i) * time.Minute)
		v.UsersPerMinute = append(v.UsersPerMinute, minuteUsers{Minute: minute.Format("15:04"), Users: users})
	}
	return v
}

// sortedCounts sorts counts in descending order of count, and by name for equal counts.
func sortedCounts(counts map[string]int) []count {
	sorted := make([]count, 0, len(counts))
	for name, n := range counts {
		sorted = append(sorted, count{Name: name, Count: n})
	}
	slices.SortFunc(sorted, func(a, b count) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Name, b.Name))
	})
	return sorted
}

// popupRows returns the rows of the popups in headlines, in descending order of displays, and by headline and ID for equal displays.
func popupRows(popups map[string]PopupCounts, headlines map[string]string) []popupRow {
	rows := make([]popupRow, 0, len(headlines))
	for id, headline := range headlines {
		rows = append(rows, popupRow{ID: id, Headline: headline, PopupCounts: popups[id]})
	}
	slices.SortFunc(rows, func(a, b popupRow) int {
		return cmp.Or(cmp.Compare(b.Displays, a.Displays), strings.Compare(a.Headline, b.Headline), strings.Compare(a.ID, b.ID))
	})
	return rows
}
