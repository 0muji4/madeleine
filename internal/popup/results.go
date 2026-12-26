package popup

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
)

var resultsTemplate = template.Must(template.New("results").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Results: {{.Popup.Headline}}</title>
<h1>Results: {{.Popup.Headline}}</h1>
{{with .ControlShare}}<p role="alert">The control group is {{.}} of the users, while {{$.Popup.HoldoutPercent}}% is registered. Find the cause, such as an SDK that fails to count one of the groups, before you use the verdict.
{{end}}<p>The table counts the users who matched the delivery conditions during the delivery period.
{{with .Popup.ConversionEventName}}<p>Conversion event: {{.}} within {{$.Popup.ConversionWindowDays}} {{if eq $.Popup.ConversionWindowDays 1}}day{{else}}days{{end}} after matching the delivery conditions
{{else}}<p>The popup has no conversion event. Register one on the <a href="/popups/{{.Popup.ID}}">edit page</a> to see conversion rates.
{{end}}<table>
<tr><th>Group</th><th>Users who matched the delivery conditions</th>{{if .Popup.ConversionEventName}}<th>Users who converted</th><th>Conversion rate</th>{{end}}</tr>
{{range .Rows}}<tr><td>{{.Group}}</td><td>{{.Users}}</td>{{if $.Popup.ConversionEventName}}<td>{{.Converted}}</td><td>{{.Rate}}</td>{{end}}</tr>
{{end}}</table>
{{with .Difference}}<p>Difference: {{.}}.
{{end}}{{with .Verdict}}<p>Verdict: {{.}}.
{{else}}{{if not .JudgedAt.IsZero}}<p>The verdict appears at {{datetime .JudgedAt .Location}}, when the delivery period, the conversion window and the 72 hours in which late events arrive have passed.
{{end}}{{end}}<p><a href="/popups">Back to the list</a></p>
`))

type resultsData struct {
	Popup      Popup
	Rows       []resultRow
	Difference string
	// ControlShare is the share of the control group among the users, shown when it drifted from the registered percentage.
	ControlShare string
	// JudgedAt is the time from which the verdict is shown. It is zero if the popup has no verdict.
	JudgedAt time.Time
	Verdict  string
	Location *time.Location
}

type resultRow struct {
	Group     string
	Users     int
	Converted int
	Rate      string
}

// Results shows the conversion rates of the shown group and the control group of the popup whose ID is id in the path,
// and the verdict once the results no longer change.
func (p *Pages) Results(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	users, err := p.listExposedUsers(r.Context(), popup)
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
		if u.holdout {
			c = &control
		}
		c.users++
		if u.converted {
			c.converted++
		}
	}
	data := resultsData{Popup: popup, Rows: []resultRow{groupRow("Shown group", shown)}, Location: p.location}
	if popup.HoldoutPercent > 0 || control.users > 0 {
		data.Rows = append(data.Rows, groupRow("Control group", control))
	}
	if popup.ConversionEventName != "" && shown.users > 0 && control.users > 0 {
		data.Difference = fmt.Sprintf("%+.1f points", 100*(shown.rate()-control.rate()))
	}
	if popup.HoldoutPercent > 0 {
		if ratioDrifted(users, popup.HoldoutPercent) {
			data.ControlShare = fmt.Sprintf("%.1f%%", 100*float64(control.users)/float64(len(users)))
		}
		if popup.ConversionEventName != "" {
			data.JudgedAt = judgedAt(popup)
		}
		if p.judged(popup) {
			data.Verdict = verdict(shown, control)
		}
	}
	render(w, http.StatusOK, resultsTemplate, data)
}

func groupRow(group string, c groupCount) resultRow {
	row := resultRow{Group: group, Users: c.users, Converted: c.converted, Rate: "–"}
	if c.users > 0 {
		row.Rate = fmt.Sprintf("%.1f%%", 100*c.rate())
	}
	return row
}

// judgedAt returns the time after which no more users or conversions of p arrive: the conversion window of the users
// who matched at the end of the delivery period has passed, and so has the time in which the delivery server accepts late events.
func judgedAt(p Popup) time.Time {
	return p.EndsAt.Add(p.conversionWindow() + collect.MaxAge)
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
func ratioDrifted(users []exposedUser, holdoutPercent int) bool {
	// Without a drift, the factor reaches 100 with a probability of at most 1%, however many users it is checked at.
	const threshold = 100
	// The alternative spreads the share around the registered one by about 4 points at 20%.
	const concentration = 100
	registered := float64(holdoutPercent) / 100
	factor := 1.0
	var held, all float64
	for _, u := range users {
		if u.holdout {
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
