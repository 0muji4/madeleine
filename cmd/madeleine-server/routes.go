package main

import (
	"net/http"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/live"
	"github.com/0muji4/madeleine/internal/popup"
	"github.com/0muji4/madeleine/internal/reference"
)

// addRoutes は、Web サイトとユーザーのブラウザから届くリクエストのパスを mux に登録する。
// Web サイトのロードバランサーは、Web サイトと同じオリジンの /madeleine/ 以下へのリクエストを配信サーバーに転送する。
// /madeleine/ 以下のリクエストは、合わせて concurrency 件まで同時に処理する。
func addRoutes(mux *http.ServeMux, concurrency int, events *collect.Handler, images *popup.ImageHandler) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	madeleine := http.NewServeMux()
	madeleine.Handle("POST /madeleine/v1/events", collect.LimitPerVisitor(events))
	madeleine.Handle("GET /madeleine/images/{hash}", images)
	mux.Handle("/madeleine/", collect.LimitConcurrency(concurrency, madeleine))
}

// addOperatorRoutes は、運用者向けのページのパスを mux に登録する。
func addOperatorRoutes(mux *http.ServeMux, references *reference.Pages, popups *popup.Pages, images *popup.ImageHandler, liveViews *live.Pages) {
	mux.HandleFunc("GET /visitors", references.Visitors)
	mux.HandleFunc("GET /visitors/{id}", references.Events)
	mux.HandleFunc("GET /popups", popups.List)
	mux.HandleFunc("GET /popups/new", popups.NewForm)
	mux.HandleFunc("POST /popups", popups.Create)
	mux.HandleFunc("GET /popups/{id}", popups.Edit)
	mux.HandleFunc("POST /popups/{id}", popups.Update)
	mux.HandleFunc("GET /live", liveViews.Show)
	// 変更のページが、登録した画像を示すために読み込む。
	mux.Handle("GET /madeleine/images/{hash}", images)
}
