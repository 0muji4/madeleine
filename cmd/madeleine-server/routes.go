package main

import (
	"net/http"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/popup"
	"github.com/0muji4/madeleine/internal/reference"
)

// addRoutes は、Web サイトとユーザーのブラウザから届くリクエストのパスを mux に登録する。
// Web サイトのロードバランサーは、Web サイトと同じオリジンの /madeleine/ 以下へのリクエストを配信サーバーに転送する。
func addRoutes(mux *http.ServeMux, concurrency int, events *collect.Handler) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("POST /madeleine/v1/events", collect.LimitConcurrency(concurrency, collect.LimitPerVisitor(events)))
}

// addOperatorRoutes は、運用者向けのページのパスを mux に登録する。
func addOperatorRoutes(mux *http.ServeMux, references *reference.Pages, popups *popup.Pages) {
	mux.HandleFunc("GET /visitors", references.Visitors)
	mux.HandleFunc("GET /visitors/{id}", references.Events)
	mux.HandleFunc("GET /popups", popups.List)
	mux.HandleFunc("GET /popups/new", popups.NewForm)
	mux.HandleFunc("POST /popups", popups.Create)
	mux.HandleFunc("GET /popups/{id}", popups.Edit)
	mux.HandleFunc("POST /popups/{id}", popups.Update)
}
