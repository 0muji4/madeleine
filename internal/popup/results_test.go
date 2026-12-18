package popup

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestProbabilityShownIsHigher(t *testing.T) {
	// The probabilities are numerical integrals of the beta densities, computed independently of the closed form.
	tests := []struct {
		name    string
		shown   groupCount
		control groupCount
		want    float64
	}{
		{name: "table_1_of_the_prd", shown: groupCount{users: 4000, converted: 480}, control: groupCount{users: 1000, converted: 100}, want: 0.9606219943176637},
		{name: "same_rates_with_100_users", shown: groupCount{users: 100, converted: 12}, control: groupCount{users: 100, converted: 10}, want: 0.6707204652120804},
		{name: "lower_rate", shown: groupCount{users: 1000, converted: 100}, control: groupCount{users: 1000, converted: 120}, want: 0.07681656102644034},
		{name: "few_users", shown: groupCount{users: 2, converted: 1}, control: groupCount{users: 1, converted: 1}, want: 0.3},
		{name: "no_users", shown: groupCount{}, control: groupCount{}, want: 0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := probabilityShownIsHigher(tt.shown, tt.control)

			if math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("probabilityShownIsHigher(%+v, %+v) = %v, want %v", tt.shown, tt.control, got, tt.want)
			}
		})
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		name    string
		shown   groupCount
		control groupCount
		want    string
	}{
		// The probability that the shown group is higher is 96.1%, which does not reach 97.5%.
		{name: "table_1_of_the_prd", shown: groupCount{users: 4000, converted: 480}, control: groupCount{users: 1000, converted: 100}, want: "No difference found. The popup may still have an effect that this number of users could not confirm"},
		// 97.8%.
		{name: "same_rates_with_1.3_times_the_users", shown: groupCount{users: 5200, converted: 624}, control: groupCount{users: 1300, converted: 130}, want: "Raised the conversion rate"},
		// 3.2%, which does not reach 2.5%.
		{name: "lower_rate_with_the_users_of_table_1", shown: groupCount{users: 4000, converted: 400}, control: groupCount{users: 1000, converted: 120}, want: "No difference found. The popup may still have an effect that this number of users could not confirm"},
		// 1.8%.
		{name: "lower_rate", shown: groupCount{users: 1000, converted: 100}, control: groupCount{users: 1000, converted: 130}, want: "Lowered the conversion rate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := verdict(tt.shown, tt.control)

			if got != tt.want {
				t.Errorf("verdict(%+v, %+v) = %q, want %q", tt.shown, tt.control, got, tt.want)
			}
		})
	}
}

func TestRatioDrifted(t *testing.T) {
	held, shown := exposedUser{holdout: true}, exposedUser{}
	twentyPercent := []exposedUser{held, shown, shown, shown, shown}
	thirtyPercent := []exposedUser{held, held, held, shown, shown, shown, shown, shown, shown, shown}
	fifteenPercent := slices.Concat(slices.Repeat([]exposedUser{held}, 3), slices.Repeat([]exposedUser{shown}, 17))
	// The expected values follow the largest Bayes factor along the users, computed separately:
	// 1.0, 47.6, 597 and 773 against a registered 20%.
	tests := []struct {
		name  string
		users []exposedUser
		want  bool
	}{
		{name: "registered_share_for_1000_users", users: slices.Repeat(twentyPercent, 200), want: false},
		{name: "30_percent_for_200_users", users: slices.Repeat(thirtyPercent, 20), want: false},
		{name: "30_percent_for_300_users", users: slices.Repeat(thirtyPercent, 30), want: true},
		{name: "30_percent_and_then_15_percent", users: slices.Concat(slices.Repeat(thirtyPercent, 30), slices.Repeat(fifteenPercent, 35)), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ratioDrifted(tt.users, 20)

			if got != tt.want {
				t.Errorf("ratioDrifted(%d users, 20) = %v, want %v", len(tt.users), got, tt.want)
			}
		})
	}
}

func TestResultsTemplateShowsADrift(t *testing.T) {
	data := resultsData{
		Popup:        Popup{ID: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", Headline: "Year-end sale now on", HoldoutPercent: 20},
		Rows:         []resultRow{{Group: "Shown group", Users: 210, Rate: "–"}, {Group: "Control group", Users: 90, Rate: "–"}},
		ControlShare: "30.0%",
		Location:     jst,
	}
	const want = "The control group is 30.0% of the users, while 20% is registered."
	var page strings.Builder

	err := resultsTemplate.Execute(&page, data)

	if err != nil {
		t.Fatalf("rendering the results: %v", err)
	}
	if !strings.Contains(page.String(), want) {
		t.Errorf("results page does not contain %q:\n%s", want, page.String())
	}
}
