// Package setting holds the global configuration, read from the environment.
package setting

import (
	"os"
	"strconv"
)

var (
	// HTTPAddr is the listen address.
	HTTPAddr = ":3000"
	// DBType is "sqlite" or "postgres".
	DBType = "sqlite"
	// DBDSN is a file path for sqlite or a connection string for postgres.
	DBDSN = "data/paste.db"
	// StaticRoot is where templates/ and public/ are read from in non-bindata builds.
	StaticRoot = "."

	// MaxSize is the largest paste in bytes.
	MaxSize int64 = 10 << 30

	// StoragePath is the directory for paste contents when S3 is not configured.
	StoragePath = "data/blobs"
	// S3URL enables S3 storage (path-style, e.g. http://rustfs.s3.svc.cluster.local:9000).
	S3URL = ""
	// S3AccessKey is the S3 access key.
	S3AccessKey = ""
	// S3SecretKey is the S3 secret key.
	S3SecretKey = ""
	// S3Bucket is the bucket for paste contents.
	S3Bucket = ""
	// S3Region is the S3 signing region.
	S3Region = "us-east-1"

	// CookieSecure marks the owner cookie Secure; turn off for plain-http local runs.
	CookieSecure = true
)

// Load reads PASTE_* environment variables.
func Load() {
	HTTPAddr = env("PASTE_HTTP_ADDR", HTTPAddr)
	DBType = env("PASTE_DB_TYPE", DBType)
	DBDSN = env("PASTE_DB_DSN", DBDSN)
	StaticRoot = env("PASTE_STATIC_ROOT", StaticRoot)
	if v, err := strconv.ParseInt(os.Getenv("PASTE_MAX_SIZE"), 10, 64); err == nil && v > 0 {
		MaxSize = v
	}
	StoragePath = env("PASTE_STORAGE_PATH", StoragePath)
	// self-service creates these from coldStorage.targetEnvPrefix: PASTE_S3_
	S3URL = env("PASTE_S3_URL", S3URL)
	S3AccessKey = env("PASTE_S3_ACCESS_KEY", S3AccessKey)
	S3SecretKey = env("PASTE_S3_SECRET_KEY", S3SecretKey)
	S3Bucket = env("PASTE_S3_BUCKET_NAME", S3Bucket)
	S3Region = env("PASTE_S3_REGION", S3Region)
	CookieSecure = env("PASTE_COOKIE_SECURE", "true") != "false"
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
