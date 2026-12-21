// Package reference provides pages on which engineers view recorded events.
package reference

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pages serves the pages for viewing recorded events.
type Pages struct {
	pool     *pgxpool.Pool
	location *time.Location
	now      func() time.Time
}

// NewPages returns the pages for viewing the events recorded in the database of pool.
// Dates specified on the pages are treated as dates in location.
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location, now: time.Now}
}
