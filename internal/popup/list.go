package popup

import (
	"log"
	"net/http"
	"time"

	"github.com/0muji4/madeleine/internal/api"
)

// listedPopup is a popup as the page with the registered popups receives it. The times are in datetimeLayout.
type listedPopup struct {
	ID            string `json:"id"`
	Headline      string `json:"headline"`
	Path          string `json:"path"`
	PathMatch     string `json:"path_match"`
	IOSScreen     string `json:"ios_screen"`
	AndroidScreen string `json:"android_screen"`
	StartsAt      string `json:"starts_at"`
	EndsAt        string `json:"ends_at"`
	RegisteredAt  string `json:"registered_at"`
	RedisplayDays int    `json:"redisplay_days"`
	Priority      string `json:"priority"`
	Audience      string `json:"audience"`
	// TreatmentPercent is 0 if the popup is delivered to every user, without a comparison.
	TreatmentPercent int `json:"treatment_percent"`
}

func newListedPopup(p Popup, location *time.Location) listedPopup {
	return listedPopup{
		ID:               p.ID,
		Headline:         p.Headline,
		Path:             p.Path,
		PathMatch:        p.PathMatch,
		IOSScreen:        p.IOSScreen,
		AndroidScreen:    p.AndroidScreen,
		StartsAt:         p.StartsAt.In(location).Format(datetimeLayout),
		EndsAt:           p.EndsAt.In(location).Format(datetimeLayout),
		RegisteredAt:     p.RegisteredAt.In(location).Format(datetimeLayout),
		RedisplayDays:    p.RedisplayDays,
		Priority:         priorityName(p.Priority),
		Audience:         p.Audience.Sentence(location),
		TreatmentPercent: p.TreatmentPercent,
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
	api.WriteJSON(w, http.StatusOK, listed)
}
