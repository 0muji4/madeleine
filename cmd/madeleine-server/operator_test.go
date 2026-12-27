package main

import (
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/0muji4/madeleine/internal/operator"
)

func TestRunCommandRejectsWrongArguments(t *testing.T) {
	tests := [][]string{
		{"help"},
		{"operator", "add"},
		{"operator", "add", "Hanako", "Tanaka"},
		{"operator", "delete", "Hanako Tanaka"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			err := runCommand(t.Context(), &operator.Store{}, &url.URL{}, args, io.Discard)

			if !errors.Is(err, errOperatorUsage) {
				t.Errorf("runCommand(%q) = %v, want the usage", args, err)
			}
		})
	}
}
