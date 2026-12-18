package popup

import (
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
)

var resultsTemplate = template.Must(template.New("results").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Results: {{.Popup.Headline}}</title>
<h1>Results: {{.Popup.Headline}}</h1>
{{with .Popup.ConversionEventName}}<p>Conversion event: {{.}} within {{$.Popup.ConversionWindowDays}} {{if eq $.Popup.ConversionWindowDays 1}}day{{else}}days{{end}} after matching the delivery conditions
{{else}}<p>The popup has no conversion event. Register one on the <a href="/popups/{{.Popup.ID}}">edit page</a> to see conversion rates.
{{end}}<table>
<tr><th>Group</th><th>Users who matched the delivery conditions</th>{{if .Popup.ConversionEventName}}<th>Users who converted</th><th>Conversion rate</th>{{end}}</tr>
{{range .Rows}}<tr><td>{{.Group}}</td><td>{{.Users}}</td>{{if $.Popup.ConversionEventName}}<td>{{.Converted}}</td><td>{{.Rate}}</td>{{end}}</tr>
{{end}}</table>
{{with .Comparison}}<p>Difference: {{.Difference}}. Confidence: {{.Confidence}}.
{{end}}<p><a href="/popups">Back to the list</a></p>
`))

type resultsData struct {
	Popup      Popup
	Rows       []resultRow
	Comparison *comparison
}

type resultRow struct {
	Group     string
	Users     int
	Converted int
	Rate      string
}

type comparison struct {
	Difference string
	Confidence string
}

// Results shows the conversion rates of the shown group and the control group of the popup whose ID is id in the path.
func (p *Pages) Results(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	shown, control, err := countConversions(r.Context(), p.pool, popup)
	if err != nil {
		log.Printf("popup: counting conversions: %v", err)
		http.Error(w, "counting conversions failed", http.StatusInternalServerError)
		return
	}
	data := resultsData{Popup: popup, Rows: []resultRow{groupRow("Shown group", shown)}}
	if popup.HoldoutPercent > 0 || control.users > 0 {
		data.Rows = append(data.Rows, groupRow("Control group", control))
	}
	if popup.ConversionEventName != "" && shown.users > 0 && control.users > 0 {
		data.Comparison = compare(shown, control)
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

// compare returns the difference between the conversion rates of shown and control, and the probability that its direction is right.
func compare(shown, control groupCount) *comparison {
	difference := 100 * (shown.rate() - control.rate())
	confidence := probabilityShownIsHigher(shown, control)
	if difference < 0 {
		confidence = 1 - confidence
	}
	return &comparison{
		Difference: fmt.Sprintf("%+.1f points", difference),
		Confidence: fmt.Sprintf("%.0f%%", 100*confidence),
	}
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
