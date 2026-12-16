// madeleine-server は Web サイトからイベントを受けて記録する配信サーバーである。
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"
	// 実行環境にタイムゾーンのデータがなくても、TZ で指定したタイムゾーンを使えるようにする。
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/live"
	"github.com/0muji4/madeleine/internal/migration"
	"github.com/0muji4/madeleine/internal/operator"
	"github.com/0muji4/madeleine/internal/popup"
	"github.com/0muji4/madeleine/internal/record"
	"github.com/0muji4/madeleine/internal/reference"
)

func main() {
	ctx := context.Background()
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		var level slog.Level
		if err := level.UnmarshalText([]byte(v)); err != nil {
			log.Fatalf("LOG_LEVEL must be DEBUG, INFO, WARN or ERROR: %v", err)
		}
		slog.SetLogLoggerLevel(level)
	}
	origin := os.Getenv("WEBSITE_ORIGIN")
	if origin == "" {
		log.Fatal("WEBSITE_ORIGIN is not set")
	}
	// DATABASE_URL の pool_max_conns で、PostgreSQL への接続の数の上限を指定できる。
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err := migration.Apply(ctx, pool); err != nil {
		log.Fatal(err)
	}

	// 集計を作り直してからイベントの受付を始め、作り直しの読み出しと記録したイベントの加算が重ならないようにする。
	aggregation := live.NewAggregation()
	if err := aggregation.Load(ctx, pool, time.Now()); err != nil {
		log.Fatal(err)
	}
	go func() {
		for now := range time.Tick(time.Minute) {
			aggregation.Expire(now)
		}
	}()
	recorder := &record.Recorder{Pool: pool, Recorded: aggregation.Add}
	if err := recorder.CreateEventPartitions(ctx, time.Now()); err != nil {
		log.Fatal(err)
	}
	go func() {
		for now := range time.Tick(24 * time.Hour) {
			if err := recorder.CreateEventPartitions(ctx, now); err != nil {
				log.Printf("creating event partitions: %v", err)
			}
		}
	}()
	go func() {
		for now := range time.Tick(time.Minute) {
			if err := recorder.DeleteExpiredEventIDs(ctx, now); err != nil {
				log.Printf("deleting expired event IDs: %v", err)
			}
		}
	}()

	operatorAddr := os.Getenv("OPERATOR_ADDR")
	if operatorAddr == "" {
		operatorAddr = operator.DefaultAddr
	}
	images := popup.NewImageHandler(pool)
	operatorMux := http.NewServeMux()
	addOperatorRoutes(operatorMux, reference.NewPages(pool, time.Local), popup.NewPages(pool, time.Local), images, live.NewPages(aggregation, time.Local))
	go func() {
		log.Fatal(http.ListenAndServe(operatorAddr, operator.Protect(operatorMux)))
	}()

	mux := http.NewServeMux()
	// 接続の上限の 4 倍までにして、PostgreSQL への接続を待つリクエストを接続 1 本あたり 3 件までにする。
	concurrency := 4 * int(pool.Config().MaxConns)
	addRoutes(mux, concurrency, &collect.Handler{Recorder: recorder, Decider: popup.NewDecider(pool), Origin: origin}, images)
	server, err := newServer(mux, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(server.ListenAndServe())
}
