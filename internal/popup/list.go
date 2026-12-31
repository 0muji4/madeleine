package popup

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"time"
)

// listedPopup is a popup as the page with the registered popups receives it. The times are in datetimeLayout.
type listedPopup struct {
	ID             string `json:"id"`
	Headline       string `json:"headline"`
	Path           string `json:"path"`
	PathMatch      string `json:"path_match"`
	IOSScreen      string `json:"ios_screen"`
	AndroidScreen  string `json:"android_screen"`
	StartsAt       string `json:"starts_at"`
	EndsAt         string `json:"ends_at"`
	RegisteredAt   string `json:"registered_at"`
	RedisplayDays  int    `json:"redisplay_days"`
	Priority       string `json:"priority"`
	Audience       string `json:"audience"`
	HoldoutPercent int    `json:"holdout_percent"`
}

func newListedPopup(p Popup, location *time.Location) listedPopup {
	i := slices.IndexFunc(priorities, func(l priority) bool { return l.Value == p.Priority })
	return listedPopup{
		ID:             p.ID,
		Headline:       p.Headline,
		Path:           p.Path,
		PathMatch:      p.PathMatch,
		IOSScreen:      p.IOSScreen,
		AndroidScreen:  p.AndroidScreen,
		StartsAt:       p.StartsAt.In(location).Format(datetimeLayout),
		EndsAt:         p.EndsAt.In(location).Format(datetimeLayout),
		RegisteredAt:   p.RegisteredAt.In(location).Format(datetimeLayout),
		RedisplayDays:  p.RedisplayDays,
		Priority:       priorities[i].Name,
		Audience:       p.Audience.Sentence(location),
		HoldoutPercent: p.HoldoutPercent,
	}
}

// List returns the registered popups as JSON, newest first.
func (p *Pages) List(w http.ResponseWriter, r *http.Request) {
	popups, err := listPopups(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing popups: %v", err)
		http.Error(w, "listing popups failed", http.StatusInternalServerError)
		return
	}
	listed := make([]listedPopup, len(popups))
	for i, popup := range popups {
		listed[i] = newListedPopup(popup, p.location)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(listed); err != nil {
		log.Printf("popup: writing the list of popups: %v", err)
	}
}
