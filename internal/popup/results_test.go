package popup

import (
	"math"
	"testing"

	"github.com/google/go-cmp/cmp"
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

func TestCompare(t *testing.T) {
	tests := []struct {
		name    string
		shown   groupCount
		control groupCount
		want    *comparison
	}{
		{name: "table_1_of_the_prd", shown: groupCount{users: 4000, converted: 480}, control: groupCount{users: 1000, converted: 100}, want: &comparison{Difference: "+2.0 points", Confidence: "96%"}},
		{name: "lower_rate", shown: groupCount{users: 1000, converted: 100}, control: groupCount{users: 1000, converted: 120}, want: &comparison{Difference: "-2.0 points", Confidence: "92%"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compare(tt.shown, tt.control)

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("compare(%+v, %+v) mismatch (-want +got):\n%s", tt.shown, tt.control, diff)
			}
		})
	}
}
