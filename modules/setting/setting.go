// Package setting holds the global configuration, read from the environment.
package setting

import "os"

var (
	// HTTPAddr is the listen address.
	HTTPAddr = ":3000"
	// DBType is "sqlite" or "postgres".
	DBType = "sqlite"
	// DBDSN is a file path for sqlite or a connection string for postgres.
	DBDSN = "data/template.db"
	// StaticRoot is where templates/ and public/ are read from in non-bindata builds.
	StaticRoot = "."
)

// Load reads TEMPLATE_* environment variables.
func Load() {
	HTTPAddr = env("TEMPLATE_HTTP_ADDR", HTTPAddr)
	DBType = env("TEMPLATE_DB_TYPE", DBType)
	DBDSN = env("TEMPLATE_DB_DSN", DBDSN)
	StaticRoot = env("TEMPLATE_STATIC_ROOT", StaticRoot)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
