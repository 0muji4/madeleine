package popup

import (
	"slices"
	"testing"
)

func TestParseVersion(t *testing.T) {
	tests := []struct {
		version string
		want    version
		wantOK  bool
	}{
		{version: "3.10.0", want: version{3, 10}, wantOK: true},
		{version: "3", want: version{3}, wantOK: true},
		{version: "0.0", want: version{0}, wantOK: true},
		{version: "3.2.0-beta", wantOK: false},
		{version: "3..2", wantOK: false},
		{version: "", wantOK: false},
		{version: "18446744073709551616", wantOK: false},
	}
	for _, tt := range tests {
		got, ok := parseVersion(tt.version)

		if ok != tt.wantOK || !slices.Equal(got, tt.want) {
			t.Errorf("parseVersion(%q) = %v, %t, want %v, %t", tt.version, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	tests := []struct {
		v, w string
		want int
	}{
		{v: "3.2", w: "3.2.0", want: 0},
		{v: "3.9", w: "3.10", want: -1},
		{v: "3.2.1", w: "3.2", want: 1},
		{v: "2.9.9", w: "3", want: -1},
	}
	for _, tt := range tests {
		v, _ := parseVersion(tt.v)
		w, _ := parseVersion(tt.w)

		if got := v.compare(w); got != tt.want {
			t.Errorf("%s.compare(%s) = %d, want %d", tt.v, tt.w, got, tt.want)
		}
	}
}
