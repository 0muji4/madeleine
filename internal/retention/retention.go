// Package retention defines how long after their occurrence the delivery server shows events.
package retention

import "time"

// Months is the number of months after their occurrence during which the delivery server shows events.
const Months = 2

// Oldest returns the earliest occurrence time of the events that the delivery server shows at now.
func Oldest(now time.Time) time.Time {
	return now.AddDate(0, -Months, 0)
}
