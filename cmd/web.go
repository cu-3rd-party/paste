package cmd

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/pxc1984/template-go-htmx/models/db"
	"github.com/pxc1984/template-go-htmx/modules/setting"
	"github.com/pxc1984/template-go-htmx/routers"

	"github.com/urfave/cli/v3"
)

func cmdWeb() *cli.Command {
	return &cli.Command{
		Name:  "web",
		Usage: "Start the web server",
		Action: func(ctx context.Context, _ *cli.Command) error {
			setting.Load()
			if err := db.InitEngine(ctx); err != nil {
				return err
			}
			slog.Info("listening", "addr", setting.HTTPAddr)
			srv := &http.Server{
				Addr:              setting.HTTPAddr,
				Handler:           routers.NormalRoutes(),
				ReadHeaderTimeout: 10 * time.Second,
			}
			return srv.ListenAndServe()
		},
	}
}

func cmdMigrate() *cli.Command {
	return &cli.Command{
		Name:  "migrate",
		Usage: "Apply database migrations and exit",
		Action: func(ctx context.Context, _ *cli.Command) error {
			setting.Load()
			return db.InitEngine(ctx)
		},
	}
}
