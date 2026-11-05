// Package web registers the HTML (htmx) routes.
package web

import (
	"net/http"

	"git.cu3rd.ru/cu3rd/paste/models/db"
	"git.cu3rd.ru/cu3rd/paste/modules/assets"
	"git.cu3rd.ru/cu3rd/paste/routers/web/paste"
	"git.cu3rd.ru/cu3rd/paste/services/context"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Routes returns the router for the web UI.
func Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer, securityHeaders)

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
		// rejects cross-site POST/PATCH/DELETE using Sec-Fetch-Site / Origin;
		// curl sends neither and passes
		r.Use(http.NewCrossOriginProtection().Handler)

		r.Method(http.MethodGet, "/", context.Handler(paste.New))
		r.Method(http.MethodPost, "/", context.Handler(paste.Create))
		r.Route("/{slug:[A-Za-z0-9]{8}}", func(r chi.Router) {
			r.Method(http.MethodGet, "/", context.Handler(paste.View))
			r.Method(http.MethodGet, "/raw", context.Handler(paste.Raw))
			r.Method(http.MethodGet, "/download", context.Handler(paste.Download))
			r.Method(http.MethodPost, "/delete", context.Handler(paste.Delete))
		})
	})
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
