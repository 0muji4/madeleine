// madeleine-server is the delivery server that receives events from a website and records them.
// With the operator command, it adds and stops the operators who can log in to the operator pages.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"
	// Let the server use the time zone set in TZ even when the runtime has no time zone data.
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/country"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/live"
	"github.com/0muji4/madeleine/internal/migration"
	"github.com/0muji4/madeleine/internal/operator"
	"github.com/0muji4/madeleine/internal/popup"
	"github.com/0muji4/madeleine/internal/record"
	"github.com/0muji4/madeleine/internal/reference"
	"github.com/0muji4/madeleine/internal/userproperty"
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
	operatorOrigin, err := operator.ParseOrigin(os.Getenv("OPERATOR_ORIGIN"))
	if err != nil {
		log.Fatalf("OPERATOR_ORIGIN: %v", err)
	}
	// The pool_max_conns parameter of DATABASE_URL sets the maximum number of connections to PostgreSQL.
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	operators := &operator.Store{Pool: pool}
	if len(os.Args) > 1 {
		if err := runCommand(ctx, operators, operatorOrigin, os.Args[1:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	origin := os.Getenv("WEBSITE_ORIGIN")
	if origin == "" {
		log.Fatal("WEBSITE_ORIGIN is not set")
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

	popups := popup.NewPages(pool, time.Local)
	popups.WebsiteOrigin = origin

	// Without object storage, the delivery server keeps every month of events in PostgreSQL, so that no event is lost.
	if bucket := os.Getenv("EXPORT_BUCKET"); bucket != "" {
		storage, err := export.NewS3(ctx, bucket, os.Getenv("EXPORT_ENDPOINT"))
		if err != nil {
			log.Fatal(err)
		}
		popups.Storage = storage
		exporter := &record.Exporter{Pool: pool, Storage: storage}
		go func() {
			for now := time.Now(); ; now = <-time.After(24 * time.Hour) {
				if err := exporter.Run(ctx, now); err != nil {
					log.Printf("exporting events: %v", err)
				}
			}
		}()
	}

	// The operator updates the database of countries by replacing its file.
	countries := country.Open(os.Getenv("COUNTRY_DATABASE"))
	go func() {
		for range time.Tick(time.Hour) {
			countries.Reload()
		}
	}()
	locator := collect.Locator{Countries: countries}
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		if locator.TrustedProxies, err = strconv.Atoi(v); err != nil || locator.TrustedProxies < 0 {
			log.Fatalf("TRUSTED_PROXIES must be the number of proxies in front of the delivery server: %q", v)
		}
	}

	keyHashes, err := userproperty.ParseKeyHashes(os.Getenv("API_KEY_HASHES"))
	if err != nil {
		log.Fatalf("API_KEY_HASHES: %v", err)
	}

	images := popup.NewImageHandler(pool)
	operatorMux := http.NewServeMux()
	popups.CountryDatabase = countries
	addOperatorRoutes(operatorMux, reference.NewPages(pool, time.Local), popups, images, live.NewPages(aggregation, pool, time.Local), userproperty.NewPages(recorder))
	operatorHandler, err := operator.NewHandler(operators, operatorOrigin, operatorMux)
	if err != nil {
		log.Fatal(err)
	}
	operatorServer, err := newServer(cmp.Or(os.Getenv("OPERATOR_ADDR"), ":8081"), operatorHandler, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		log.Fatal(operatorServer.ListenAndServe())
	}()

	mux := http.NewServeMux()
	// Allow up to 4 times the connection limit, so that at most 3 requests wait for each connection to PostgreSQL.
	concurrency := 4 * int(pool.Config().MaxConns)
	decider := popup.NewDecider(pool)
	events := &collect.Handler{Recorder: recorder, Decider: decider, Locator: locator, Origin: origin}
	appEvents := &collect.AppHandler{Recorder: recorder, Decider: decider, Locator: locator}
	addRoutes(mux, concurrency, events, appEvents, &userproperty.APIHandler{Store: recorder, KeyHashes: keyHashes}, images)
	server, err := newServer(":8080", mux, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(server.ListenAndServe())
}
