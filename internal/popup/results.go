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
	Headline string `json:"headline"`
	// ConversionEventName is empty if the popup has no conversion event.
	ConversionEventName  string        `json:"conversion_event_name"`
	ConversionWindowDays int           `json:"conversion_window_days"`
	Groups               []groupResult `json:"groups"`
	// Difference is the difference in conversion rates. It is empty if there are none to compare.
	Difference string `json:"difference"`
	// TreatmentShare and ControlShare are the shares of the two groups among the users. They are empty unless they drifted from half.
	TreatmentShare string `json:"treatment_share"`
	ControlShare   string `json:"control_share"`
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

// Results returns the conversion rates of the treatment group and the control group of the popup whose ID is id in the path,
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
	var treatment, control groupCount
	for _, u := range users {
		c := &treatment
		if u.Holdout {
			c = &control
		}
		c.users++
		if u.Converted {
			c.converted++
		}
	}
	// A popup delivered to every user has no treatment group, because nobody is compared with the users who were shown it.
	shownTo := "Users shown the popup"
	if popup.TreatmentPercent > 0 {
		shownTo = "Treatment group"
	}
	res := results{
		Headline:             popup.Headline,
		ConversionEventName:  popup.ConversionEventName,
		ConversionWindowDays: popup.ConversionWindowDays,
		Groups:               []groupResult{newGroupResult(shownTo, treatment)},
	}
	if popup.TreatmentPercent > 0 {
		res.Groups = append(res.Groups, newGroupResult("Control group", control))
	}
	if popup.ConversionEventName != "" && treatment.users > 0 && control.users > 0 {
		res.Difference = fmt.Sprintf("%+.1f points", 100*(treatment.rate()-control.rate()))
	}
	if popup.TreatmentPercent > 0 {
		if ratioDrifted(users) {
			res.TreatmentShare = fmt.Sprintf("%.1f%%", 100*float64(treatment.users)/float64(len(users)))
			res.ControlShare = fmt.Sprintf("%.1f%%", 100*float64(control.users)/float64(len(users)))
		}
		if p.judged(popup) {
			res.Verdict = verdict(treatment, control)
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

// verdict returns whether the popup raised or lowered the conversion rate of the treatment group compared to the control group.
func verdict(treatment, control groupCount) string {
	// Each direction gets 2.5%, so that a popup without an effect gets either of them with a probability of 5%.
	switch probability := probabilityTreatmentIsHigher(treatment, control); {
	case probability >= 0.975:
		return "Raised the conversion rate"
	case probability <= 0.025:
		return "Lowered the conversion rate"
	default:
		return "No difference found. The popup may still have an effect that this number of users could not confirm"
	}
}

// ratioDrifted reports whether the share of the control group among users, in the order in which they matched the delivery conditions,
// drifted from half: whether the Bayes factor against a share of half reached 100 at any point.
func ratioDrifted(users []record.ExposedUser) bool {
	// Without a drift, the factor reaches 100 with a probability of at most 1%, however many users it is checked at.
	const threshold = 100
	// The alternative spreads the share around half by about 5 points.
	const concentration = 100
	factor := 1.0
	var treatment, control float64
	for _, u := range users {
		count := &treatment
		if u.Holdout {
			count = &control
		}
		factor *= (concentration/2 + *count) / (concentration + treatment + control) / 0.5
		*count++
		if factor >= threshold {
			return true
		}
	}
	return false
}

// probabilityTreatmentIsHigher returns the probability that the conversion rate of the treatment group is higher than that of the control group,
// when each conversion rate follows the beta distribution of a uniform prior updated by the group's counts.
func probabilityTreatmentIsHigher(treatment, control groupCount) float64 {
	aT, bT := float64(treatment.converted+1), float64(treatment.users-treatment.converted+1)
	aC, bC := float64(control.converted+1), float64(control.users-control.converted+1)
	// This is the closed form of Evan Miller's "Formulas for Bayesian A/B Testing", summed in logarithms to avoid overflow.
	p := 0.0
	for i := 0.0; i < aT; i++ {
		p += math.Exp(logBeta(aC+i, bC+bT) - math.Log(bT+i) - logBeta(1+i, bT) - logBeta(aC, bC))
	}
	return p
}

func logBeta(a, b float64) float64 {
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	return la + lb - lab
}
