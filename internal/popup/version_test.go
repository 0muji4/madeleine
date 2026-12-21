package popup

import "testing"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		version string
		want    string
		wantOK  bool
	}{
		{version: "3.10.0", want: "3.10", wantOK: true},
		{version: "3", want: "3", wantOK: true},
		{version: "0.0", want: "0", wantOK: true},
		{version: "3.2.0-beta", wantOK: false},
		{version: "3..2", wantOK: false},
		{version: "", wantOK: false},
		{version: "2147483648", wantOK: false},
	}
	for _, tt := range tests {
		got, ok := ParseVersion(tt.version)

		if ok != tt.wantOK || (ok && got.String() != tt.want) {
			t.Errorf("ParseVersion(%q) = %q, %t, want %q, %t", tt.version, got, ok, tt.want, tt.wantOK)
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
		v, _ := ParseVersion(tt.v)
		w, _ := ParseVersion(tt.w)

		if got := v.Compare(w); got != tt.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tt.v, tt.w, got, tt.want)
		}
	}
}
