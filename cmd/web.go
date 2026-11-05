package cmd

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"git.cu3rd.ru/cu3rd/paste/models/db"
	"git.cu3rd.ru/cu3rd/paste/modules/setting"
	"git.cu3rd.ru/cu3rd/paste/modules/storage"
	"git.cu3rd.ru/cu3rd/paste/routers"
	paste_service "git.cu3rd.ru/cu3rd/paste/services/paste"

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
			if err := storage.Init(ctx); err != nil {
				return err
			}
			go cleanupLoop(ctx)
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

// cleanupLoop removes expired pastes; reads already hide them, this frees the space.
func cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		n, err := paste_service.Cleanup(ctx, time.Now())
		if err != nil {
			slog.Error("cleanup", "err", err)
		} else if n > 0 {
			slog.Info("cleanup", "removed", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
