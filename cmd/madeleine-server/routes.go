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

// addOperatorRoutes registers on mux the paths that the script of the operator pages requests, and the page in the preview.
func addOperatorRoutes(mux *http.ServeMux, references *reference.Pages, popups *popup.Pages, images *popup.ImageHandler, liveViews *live.Pages, userProperties *userproperty.Pages) {
	mux.HandleFunc("GET /api/popups", popups.List)
	mux.HandleFunc("POST /api/popups", popups.Create)
	mux.HandleFunc("GET /api/popups/new", popups.New)
	mux.HandleFunc("GET /api/popups/{id}", popups.Get)
	mux.HandleFunc("PUT /api/popups/{id}", popups.Update)
	mux.HandleFunc("GET /api/popups/{id}/results", popups.Results)
	mux.HandleFunc("POST /api/audience-sentence", popups.DescribeAudience)
	mux.HandleFunc("POST /api/images", popups.AddImage)
	mux.HandleFunc("GET /api/live", liveViews.Show)
	mux.HandleFunc("GET /api/users", references.Users)
	mux.HandleFunc("GET /api/users/{id}", references.UserEvents)
	mux.HandleFunc("GET /api/users/visitors/{id}", references.VisitorEvents)
	mux.HandleFunc("POST /api/user-properties", userProperties.Import)
	mux.HandleFunc("GET /popups/preview", popups.Preview)
	mux.Handle("GET /static/", http.FileServerFS(popup.StaticFiles))
	// The preview loads it to show the uploaded image.
	mux.Handle("GET /madeleine/images/{hash}", images)
}
