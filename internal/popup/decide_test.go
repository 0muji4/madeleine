package popup

import (
	"testing"
	"time"
)

func TestPopupKeptFrom(t *testing.T) {
	startsAt := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		redisplayDays int
		lastShownAt   time.Time
		want          bool
	}{
		{name: "never_shown", lastShownAt: time.Time{}, want: false},
		{name: "shown_before_the_delivery_period", lastShownAt: startsAt.Add(-time.Microsecond), want: false},
		{name: "shown_at_the_start_of_the_delivery_period", lastShownAt: startsAt, want: true},
		{name: "shown_within_the_redisplay_days", redisplayDays: 3, lastShownAt: at.Add(-72*time.Hour + time.Microsecond), want: true},
		{name: "shown_the_redisplay_days_ago", redisplayDays: 3, lastShownAt: at.Add(-72 * time.Hour), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Popup{StartsAt: startsAt, RedisplayDays: tt.redisplayDays}

			if got := p.keptFrom(tt.lastShownAt, at); got != tt.want {
				t.Errorf("keptFrom(%v, %v) with RedisplayDays %d = %t, want %t", tt.lastShownAt, at, tt.redisplayDays, got, tt.want)
			}
		})
	}
}
