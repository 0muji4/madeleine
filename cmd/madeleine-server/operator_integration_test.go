//go:build integration

package main

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/0muji4/madeleine/internal/operator"
	"github.com/0muji4/madeleine/internal/pgtest"
)

var registrationURL = regexp.MustCompile(`(?m)^https://admin\.example\.com/register#[A-Z2-7]{26}$`)

// newOperatorCommand returns a function that runs an operator command on an empty database and returns the output.
func newOperatorCommand(t *testing.T) func(args ...string) (string, error) {
	t.Helper()
	store := &operator.Store{Pool: pgtest.NewPool(t)}
	origin := &url.URL{Scheme: "https", Host: "admin.example.com"}
	return func(args ...string) (string, error) {
		var out strings.Builder
		err := runCommand(t.Context(), store, origin, append([]string{"operator"}, args...), &out)
		return out.String(), err
	}
}

func TestOperatorCommandAddsReissuesAndStops(t *testing.T) {
	t.Parallel()
	run := newOperatorCommand(t)

	added, err := run("add", "Hanako Tanaka")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	addedURL := registrationURL.FindString(added)
	if addedURL == "" {
		t.Errorf("add wrote %q, want a registration URL", added)
	}

	reissued, err := run("reissue-url", "Hanako Tanaka")
	if err != nil {
		t.Fatalf("reissue-url: %v", err)
	}
	if got := registrationURL.FindString(reissued); got == "" || got == addedURL {
		t.Errorf("reissue-url wrote %q, want a registration URL other than %q", reissued, addedURL)
	}

	stopped, err := run("stop", "Hanako Tanaka")
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if want := "Stopped Hanako Tanaka.\n"; stopped != want {
		t.Errorf("stop wrote %q, want %q", stopped, want)
	}

	if out, err := run("reissue-url", "Hanako Tanaka"); err == nil {
		t.Errorf("reissue-url after stop wrote %q, want an error", out)
	}
}

func TestOperatorCommandRejectsNamesThatCannotBeAdded(t *testing.T) {
	t.Parallel()
	run := newOperatorCommand(t)
	if _, err := run("add", "Hanako Tanaka"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		operator string
	}{
		{name: "already_added", operator: "Hanako Tanaka"},
		{name: "blank", operator: " "},
		{name: "line_break", operator: "a\nb"},
		{name: "too_long", operator: strings.Repeat("a", 65)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if out, err := run("add", tt.operator); err == nil {
				t.Errorf("add %q wrote %q, want an error", tt.operator, out)
			}
		})
	}
}

func TestOperatorCommandListsNamesForUnknownName(t *testing.T) {
	t.Parallel()
	run := newOperatorCommand(t)
	if _, err := run("add", "Hanako Tanaka"); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"reissue-url", "stop"} {
		t.Run(command, func(t *testing.T) {
			_, err := run(command, "Tanaka")

			if err == nil || !strings.Contains(err.Error(), "Hanako Tanaka") {
				t.Errorf("%s Tanaka = %v, want an error that lists Hanako Tanaka", command, err)
			}
		})
	}
}
