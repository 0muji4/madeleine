package popup

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/record"
)

// results are the values on the results page of a popup.
type results struct {
	Headline       string `json:"headline"`
	HoldoutPercent int    `json:"holdout_percent"`
	// ConversionEventName is empty if the popup has no conversion event.
	ConversionEventName  string        `json:"conversion_event_name"`
	ConversionWindowDays int           `json:"conversion_window_days"`
	Groups               []groupResult `json:"groups"`
	// Difference is the difference in conversion rates. It is empty if there are none to compare.
	Difference string `json:"difference"`
	// ControlShare is the share of the control group among the users. It is empty unless it drifted from HoldoutPercent.
	ControlShare string `json:"control_share"`
	// Verdict is empty until the time VerdictAt, which is empty if the popup has no verdict or has it already.
	Verdict   string `json:"verdict"`
	VerdictAt string `json:"verdict_at"`
}

type groupResult struct {
	Name      string `json:"name"`
	Users     int    `json:"users"`
	Converted int    `json:"converted"`
	Rate      string `json:"rate"`
}

// Results returns the conversion rates of the shown group and the control group of the popup whose ID is id in the path,
// and the verdict once the results no longer change.
func (p *Pages) Results(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	users, err := p.exposures.ListUsers(r.Context(), p.Storage, popup.delivery())
	if err != nil {
		log.Printf("popup: listing the users who matched: %v", err)
		message := "counting conversions failed"
		if unreadable, ok := errors.AsType[*export.UnreadableError](err); ok {
			message = "The results cannot be computed, because the exported events of these days cannot be read: " + unreadable.DayList()
		}
		http.Error(w, message, http.StatusInternalServerError)
		return
	}
	var shown, control groupCount
	for _, u := range users {
		c := &shown
		if u.Holdout {
			c = &control
		}
		c.users++
		if u.Converted {
			c.converted++
		}
	}
	res := results{
		Headline:             popup.Headline,
		HoldoutPercent:       popup.HoldoutPercent,
		ConversionEventName:  popup.ConversionEventName,
		ConversionWindowDays: popup.ConversionWindowDays,
		Groups:               []groupResult{newGroupResult("Shown group", shown)},
	}
	if popup.HoldoutPercent > 0 || control.users > 0 {
		res.Groups = append(res.Groups, newGroupResult("Control group", control))
	}
	if popup.ConversionEventName != "" && shown.users > 0 && control.users > 0 {
		res.Difference = fmt.Sprintf("%+.1f points", 100*(shown.rate()-control.rate()))
	}
	if popup.HoldoutPercent > 0 {
		if ratioDrifted(users, popup.HoldoutPercent) {
			res.ControlShare = fmt.Sprintf("%.1f%%", 100*float64(control.users)/float64(len(users)))
		}
		if p.judged(popup) {
			res.Verdict = verdict(shown, control)
		} else if popup.ConversionEventName != "" {
			res.VerdictAt = judgedAt(popup).In(p.location).Format(displayLayout)
		}
	}
	api.WriteJSON(w, http.StatusOK, res)
}

// groupCount is the number of users of a group who matched the delivery conditions and the number of them who converted.
type groupCount struct {
	users     int
	converted int
}

// rate returns the conversion rate of a group with users.
func (c groupCount) rate() float64 {
	return float64(c.converted) / float64(c.users)
}

func newGroupResult(name string, c groupCount) groupResult {
	g := groupResult{Name: name, Users: c.users, Converted: c.converted, Rate: "–"}
	if c.users > 0 {
		g.Rate = fmt.Sprintf("%.1f%%", 100*c.rate())
	}
	return g
}

// delivery returns the delivery of p. It lasts until the end of the minute of p.EndsAt.
func (p Popup) delivery() record.Delivery {
	return record.Delivery{
		PopupID:              p.ID,
		StartsAt:             p.StartsAt,
		EndsAt:               p.EndsAt.Add(time.Minute),
		ConversionEventName:  p.ConversionEventName,
		ConversionWindowDays: p.ConversionWindowDays,
	}
}

// judgedAt returns the time after which no more users or conversions of p arrive: the conversion window of the users
// who matched at the end of the delivery period has passed, and so has the time in which the delivery server accepts late events.
func judgedAt(p Popup) time.Time {
	return p.EndsAt.Add(time.Duration(p.ConversionWindowDays)*24*time.Hour + collect.MaxAge)
}

// verdict returns whether the popup raised or lowered the conversion rate of the shown group compared to the control group.
func verdict(shown, control groupCount) string {
	// Each direction gets 2.5%, so that a popup without an effect gets either of them with a probability of 5%.
	switch probability := probabilityShownIsHigher(shown, control); {
	case probability >= 0.975:
		return "Raised the conversion rate"
	case probability <= 0.025:
		return "Lowered the conversion rate"
	default:
		return "No difference found. The popup may still have an effect that this number of users could not confirm"
	}
}

// ratioDrifted reports whether the share of the control group among users, in the order in which they matched the delivery conditions,
// drifted from holdoutPercent: whether the Bayes factor against the registered share reached 100 at any point.
func ratioDrifted(users []record.ExposedUser, holdoutPercent int) bool {
	// Without a drift, the factor reaches 100 with a probability of at most 1%, however many users it is checked at.
	const threshold = 100
	// The alternative spreads the share around the registered one by about 4 points at 20%.
	const concentration = 100
	registered := float64(holdoutPercent) / 100
	factor := 1.0
	var held, all float64
	for _, u := range users {
		if u.Holdout {
			factor *= (concentration*registered + held) / (concentration + all) / registered
			held++
		} else {
			factor *= (concentration*(1-registered) + all - held) / (concentration + all) / (1 - registered)
		}
		all++
		if factor >= threshold {
			return true
		}
	}
	return false
}

// probabilityShownIsHigher returns the probability that the conversion rate of the shown group is higher than that of the control group,
// when each conversion rate follows the beta distribution of a uniform prior updated by the group's counts.
func probabilityShownIsHigher(shown, control groupCount) float64 {
	aS, bS := float64(shown.converted+1), float64(shown.users-shown.converted+1)
	aC, bC := float64(control.converted+1), float64(control.users-control.converted+1)
	// This is the closed form of Evan Miller's "Formulas for Bayesian A/B Testing", summed in logarithms to avoid overflow.
	p := 0.0
	for i := 0.0; i < aS; i++ {
		p += math.Exp(logBeta(aC+i, bC+bS) - math.Log(bS+i) - logBeta(1+i, bS) - logBeta(aC, bC))
	}
	return p
}

func logBeta(a, b float64) float64 {
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	return la + lb - lab
}
