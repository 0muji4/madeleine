// madeleine-server is the delivery server that receives events from a website and records them.
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"
	// Let the server use the time zone set in TZ even when the runtime has no time zone data.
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
	// The pool_max_conns parameter of DATABASE_URL sets the maximum number of connections to PostgreSQL.
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err := migration.Apply(ctx, pool); err != nil {
		log.Fatal(err)
	}

	// Rebuild the aggregation before accepting events, so that reading for the rebuild does not overlap adding recorded events.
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
	// Allow up to 4 times the connection limit, so that at most 3 requests wait for each connection to PostgreSQL.
	concurrency := 4 * int(pool.Config().MaxConns)
	decider := popup.NewDecider(pool)
	events := &collect.Handler{Recorder: recorder, Decider: decider, Origin: origin}
	appEvents := &collect.AppHandler{Recorder: recorder, Decider: decider}
	addRoutes(mux, concurrency, events, appEvents, images)
	server, err := newServer(mux, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(server.ListenAndServe())
}
