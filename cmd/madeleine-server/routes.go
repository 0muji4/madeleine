package main

import (
	"net/http"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/live"
	"github.com/0muji4/madeleine/internal/popup"
	"github.com/0muji4/madeleine/internal/reference"
	"github.com/0muji4/madeleine/internal/userproperty"
)

// addRoutes registers on mux the paths of requests from the website, users' browsers, apps, and the servers of the website and the app.
// The website's load balancer forwards requests under /madeleine/ on the website's origin to the delivery server.
// The delivery server processes at most concurrency requests under /madeleine/ at the same time.
func addRoutes(mux *http.ServeMux, concurrency int, events *collect.Handler, appEvents *collect.AppHandler, userProperties *userproperty.APIHandler, images *popup.ImageHandler) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	madeleine := http.NewServeMux()
	madeleine.Handle("POST /madeleine/v1/events", collect.LimitPerVisitor(events))
	// Apps send to a separate path, so that the delivery server decides from the path, before reading the body, whether to check the Origin header.
	madeleine.Handle("POST /madeleine/app/v1/events", appEvents)
	madeleine.Handle("POST /madeleine/v1/user-properties", userProperties)
	madeleine.Handle("GET /madeleine/images/{hash}", images)
	mux.Handle("/madeleine/", collect.LimitConcurrency(concurrency, madeleine))
}

// addOperatorRoutes registers on mux the paths of the operator pages.
func addOperatorRoutes(mux *http.ServeMux, references *reference.Pages, popups *popup.Pages, images *popup.ImageHandler, liveViews *live.Pages, userProperties *userproperty.Pages) {
	mux.HandleFunc("GET /visitors", references.Visitors)
	mux.HandleFunc("GET /visitors/{id}", references.Events)
	mux.HandleFunc("GET /popups", popups.List)
	mux.HandleFunc("GET /popups/new", popups.NewForm)
	mux.HandleFunc("GET /popups/form.js", popup.ServeFormScript)
	mux.HandleFunc("GET /popups/preview", popups.Preview)
	mux.HandleFunc("GET /popups/preview.js", popup.ServePreviewScript)
	mux.HandleFunc("POST /popups", popups.Create)
	mux.HandleFunc("GET /popups/{id}", popups.Edit)
	mux.HandleFunc("POST /popups/{id}", popups.Update)
	mux.HandleFunc("GET /popups/{id}/results", popups.Results)
	mux.HandleFunc("GET /live", liveViews.Show)
	mux.HandleFunc("GET /user-properties", userProperties.Form)
	mux.HandleFunc("POST /user-properties", userProperties.Import)
	// The pages for registering and changing popups load it to show the uploaded image.
	mux.Handle("GET /madeleine/images/{hash}", images)
}
