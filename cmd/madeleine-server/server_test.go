package main

import (
	"net/http"
	"testing"
	"time"
)

func TestNewServerUsesDefaultTimeouts(t *testing.T) {
	server, err := newServer(":8080", http.NotFoundHandler(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	if server.ReadTimeout != 10*time.Second || server.WriteTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, WriteTimeout = %v, want 10s", server.ReadTimeout, server.WriteTimeout)
	}
	if server.IdleTimeout <= 60*time.Second {
		t.Errorf("IdleTimeout = %v, want longer than 60s", server.IdleTimeout)
	}
}

func TestNewServerReadsTimeoutsFromEnvironment(t *testing.T) {
	env := map[string]string{"READ_TIMEOUT": "5s", "WRITE_TIMEOUT": "15s", "IDLE_TIMEOUT": "350s"}

	server, err := newServer(":8080", http.NotFoundHandler(), func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}

	if server.ReadTimeout != 5*time.Second || server.WriteTimeout != 15*time.Second || server.IdleTimeout != 350*time.Second {
		t.Errorf("timeouts = %v, %v, %v, want 5s, 15s, 350s", server.ReadTimeout, server.WriteTimeout, server.IdleTimeout)
	}
}

func TestNewServerRejectsInvalidDurations(t *testing.T) {
	for _, name := range []string{"READ_TIMEOUT", "WRITE_TIMEOUT", "IDLE_TIMEOUT"} {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{name: "10"}

			_, err := newServer(":8080", http.NotFoundHandler(), func(n string) string { return env[n] })

			if err == nil {
				t.Errorf("newServer() succeeded with %s=10, want an error", name)
			}
		})
	}
}
