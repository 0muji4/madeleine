package main

import (
	"fmt"
	"net/http"
	"time"
)

// newServer creates the server that listens on addr, with the timeouts read through getenv.
func newServer(addr string, handler http.Handler, getenv func(string) string) (*http.Server, error) {
	read, err := durationEnv(getenv, "READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	write, err := durationEnv(getenv, "WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	// If the server closes a connection before the load balancer in front of it does, the load balancer may send a request on the closed connection and return 502.
	// The default is longer than 60 seconds, the default idle timeout of the AWS ALB.
	idle, err := durationEnv(getenv, "IDLE_TIMEOUT", 75*time.Second)
	if err != nil {
		return nil, err
	}
	return &http.Server{Addr: addr, Handler: handler, ReadTimeout: read, WriteTimeout: write, IdleTimeout: idle}, nil
}

func durationEnv(getenv func(string) string, name string, defaultValue time.Duration) (time.Duration, error) {
	v := getenv(name)
	if v == "" {
		return defaultValue, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return d, nil
}
