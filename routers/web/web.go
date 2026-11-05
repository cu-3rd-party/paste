// Package web registers the HTML (htmx) routes.
package web

import (
	"net/http"

	"github.com/pxc1984/template-go-htmx/models/db"
	"github.com/pxc1984/template-go-htmx/modules/assets"
	"github.com/pxc1984/template-go-htmx/routers/web/todo"
	"github.com/pxc1984/template-go-htmx/services/context"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Routes returns the router for the web UI.
func Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)

	// public/ contains assets/ (webpack output), so the URL path maps 1:1
	r.Handle("/assets/*", http.FileServerFS(assets.Public()))
	r.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.GetEngine(r.Context()).Ping(); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})

	r.Group(func(r chi.Router) {
		// rejects cross-site POST/PATCH/DELETE using Sec-Fetch-Site / Origin
		r.Use(http.NewCrossOriginProtection().Handler)

		r.Method(http.MethodGet, "/", context.Handler(todo.List))
		r.Route("/todos", func(r chi.Router) {
			r.Method(http.MethodPost, "/", context.Handler(todo.Create))
			r.Method(http.MethodPost, "/clear-done", context.Handler(todo.ClearDone))
			r.Route("/{id}", func(r chi.Router) {
				r.Method(http.MethodGet, "/", context.Handler(todo.View))
				r.Method(http.MethodGet, "/edit", context.Handler(todo.Edit))
				r.Method(http.MethodPost, "/edit", context.Handler(todo.Update))
				r.Method(http.MethodPost, "/toggle", context.Handler(todo.Toggle))
				r.Method(http.MethodPost, "/delete", context.Handler(todo.Delete))
			})
		})
	})
	return r
}
