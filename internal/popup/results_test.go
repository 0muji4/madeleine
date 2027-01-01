package popup

import (
	"math"
	"slices"
	"testing"

	"github.com/0muji4/madeleine/internal/record"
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
	control, shown := record.ExposedUser{Holdout: true}, record.ExposedUser{}
	half := []record.ExposedUser{control, shown}
	sixtyPercent := []record.ExposedUser{control, control, control, shown, shown}
	fortyPercent := []record.ExposedUser{control, control, shown, shown, shown}
	// The expected values follow the largest Bayes factor along the users, computed separately:
	// 1.0, 64.6, 400 and 400 against a share of half.
	tests := []struct {
		name  string
		users []record.ExposedUser
		want  bool
	}{
		{name: "half_for_1000_users", users: slices.Repeat(half, 500), want: false},
		{name: "60_percent_for_300_users", users: slices.Repeat(sixtyPercent, 60), want: false},
		{name: "60_percent_for_400_users", users: slices.Repeat(sixtyPercent, 80), want: true},
		{name: "60_percent_and_then_40_percent", users: slices.Concat(slices.Repeat(sixtyPercent, 80), slices.Repeat(fortyPercent, 160)), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ratioDrifted(tt.users)

			if got != tt.want {
				t.Errorf("ratioDrifted(%d users) = %v, want %v", len(tt.users), got, tt.want)
			}
		})
	}
}
