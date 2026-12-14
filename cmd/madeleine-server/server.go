package main

import (
	"fmt"
	"net/http"
	"time"
)

// newServer は、イベントを受けるサーバーを、getenv で読んだタイムアウトで作る。
func newServer(handler http.Handler, getenv func(string) string) (*http.Server, error) {
	read, err := durationEnv(getenv, "READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	write, err := durationEnv(getenv, "WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	// 前段のロードバランサーより先に接続を閉じると、ロードバランサーが閉じた接続にリクエストを送り 502 を返すことがある。
	// 既定値は、AWS の ALB のアイドルタイムアウトの既定値である 60 秒より長くする。
	idle, err := durationEnv(getenv, "IDLE_TIMEOUT", 75*time.Second)
	if err != nil {
		return nil, err
	}
	return &http.Server{Addr: ":8080", Handler: handler, ReadTimeout: read, WriteTimeout: write, IdleTimeout: idle}, nil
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
