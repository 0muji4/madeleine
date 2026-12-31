// Package reference returns the recorded events to the pages on which engineers view them.
package reference

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pages serves the values on the pages for viewing recorded events.
type Pages struct {
	pool     *pgxpool.Pool
	location *time.Location
	now      func() time.Time
}

// NewPages returns the Pages that serves the events recorded in the database of pool.
// The dates in requests and the times in responses are in location.
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location, now: time.Now}
}
