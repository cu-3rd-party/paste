// Package routers assembles the HTTP handler.
package routers

import (
	"net/http"

	"github.com/pxc1984/template-go-htmx/routers/web"
)

// NormalRoutes returns the full application handler.
func NormalRoutes() http.Handler {
	return web.Routes()
}
