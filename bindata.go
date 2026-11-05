//go:build bindata

package main

import (
	"embed"

	"github.com/pxc1984/template-go-htmx/modules/assets"
)

//go:embed templates public
var bindata embed.FS

func init() {
	assets.SetEmbedded(bindata)
}
