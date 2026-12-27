package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/0muji4/madeleine/internal/operator"
)

var errOperatorUsage = errors.New(`usage:
  madeleine-server operator add <name>          add an operator and print the registration URL
  madeleine-server operator reissue-url <name>  print a new registration URL and invalidate the unused one
  madeleine-server operator stop <name>         delete an operator with the passkeys and sessions`)

// runCommand runs the command in args, which engineers run on the host of the delivery server, and writes the result to w.
func runCommand(ctx context.Context, store *operator.Store, origin *url.URL, args []string, w io.Writer) error {
	if len(args) != 3 || args[0] != "operator" {
		return errOperatorUsage
	}
	name := args[2]
	var registration operator.Registration
	var err error
	switch args[1] {
	case "add":
		registration, err = store.Add(ctx, name, time.Now())
	case "reissue-url":
		registration, err = store.Reissue(ctx, name, time.Now())
	case "stop":
		if err := store.Stop(ctx, name); err != nil {
			return err
		}
		_, err := fmt.Fprintf(w, "Stopped %s.\n", name)
		return err
	default:
		return errOperatorUsage
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Send this URL only to %s. It works once, until %s.\n%s/register#%s\n",
		name, registration.ExpiresAt.Local().Format("2006-01-02 15:04 MST"), origin, registration.Token)
	return err
}
