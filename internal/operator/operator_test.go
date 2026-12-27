package operator

import "testing"

func TestParseOriginAcceptsOrigins(t *testing.T) {
	for _, origin := range []string{
		"https://admin.example.com",
		"https://admin.example.com:8443",
		"http://localhost:8081",
	} {
		t.Run(origin, func(t *testing.T) {
			got, err := ParseOrigin(origin)
			if err != nil {
				t.Fatalf("ParseOrigin(%q): %v", origin, err)
			}

			if got.String() != origin {
				t.Errorf("ParseOrigin(%q) = %q, want the same origin", origin, got)
			}
		})
	}
}

func TestParseOriginRejectsOtherValues(t *testing.T) {
	for _, value := range []string{
		"",
		"admin.example.com",
		"https://",
		"https://admin.example.com/",
		"https://admin.example.com/admin",
		"https://user@admin.example.com",
		"http://admin.example.com",
		"http://127.0.0.1:8081",
		"https://[::1]:8081",
		"https://Admin.example.com",
		"https://admin.example.com:443",
		"http://localhost:80",
	} {
		t.Run(value, func(t *testing.T) {
			if got, err := ParseOrigin(value); err == nil {
				t.Errorf("ParseOrigin(%q) = %q, want an error", value, got)
			}
		})
	}
}
