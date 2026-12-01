// Command server runs the Pixels API and/or background worker.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"pixels/server/internal/access"
	"pixels/server/internal/albums"
	"pixels/server/internal/auth"
	"pixels/server/internal/config"
	"pixels/server/internal/db"
	"pixels/server/internal/drive"
	"pixels/server/internal/httpapi"
	"pixels/server/internal/jobs"
	"pixels/server/internal/sources"
	"pixels/server/internal/storage"
	"pixels/server/internal/thumbs"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	runAPI := flag.Bool("api", true, "serve the HTTP API")
	runWorker := flag.Bool("worker", true, "run background jobs")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		return err
	}
	slog.Info("database ready")

	// Guest accounts that never saved anything hold no user data; tidy them up.
	if tag, err := pool.Exec(ctx, `
		DELETE FROM users u WHERE u.is_guest AND u.created_at < now() - interval '1 hour'
		  AND NOT EXISTS (SELECT 1 FROM sources WHERE user_id = u.id)
		  AND NOT EXISTS (SELECT 1 FROM albums WHERE user_id = u.id)`); err == nil && tag.RowsAffected() > 0 {
		slog.Info("removed empty guest accounts", "count", tag.RowsAffected())
	}

	store, err := storage.New(cfg.StorageDriver, cfg.StorageDir)
	if err != nil {
		return err
	}

	publicDrive, err := drive.NewWithAPIKey(ctx, cfg.GoogleAPIKey)
	if err != nil {
		return err
	}

	authSvc, err := auth.New(cfg, pool)
	if err != nil {
		return err
	}
	// Which Drive credential reads a folder: API key (public) or the owner's token (private).
	resolver := access.New(pool, publicDrive, authSvc)
	driveFor := resolver.ForSource

	// Background workers.
	workers := river.NewWorkers()
	river.AddWorker(workers, &sources.ListWorker{Pool: pool, Drive: driveFor})
	river.AddWorker(workers, &sources.OrganizeWorker{Pool: pool})
	river.AddWorker(workers, &thumbs.GCWorker{Pool: pool, Store: store})
	river.AddWorker(workers, &thumbs.Worker{
		Pool:  pool,
		Store: store,
		Drive: driveFor,
	})

	queue, err := jobs.NewClient(pool, workers, *runWorker)
	if err != nil {
		return err
	}
	if *runWorker {
		if err := queue.Start(ctx); err != nil {
			return err
		}
		defer func() {
			sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = queue.Stop(sctx)
		}()
		slog.Info("worker started")
		if n, err := thumbs.RequeuePending(ctx, pool, queue); err != nil {
			slog.Warn("requeue thumbnails", "err", err)
		} else if n > 0 {
			slog.Info("queued pending thumbnails", "count", n)
		}
		if _, err := sources.EnqueueOrganizeAll(ctx, pool, queue); err != nil {
			slog.Warn("queue organize", "err", err)
		}
	}

	if !*runAPI {
		<-ctx.Done()
		return nil
	}

	srcSvc := sources.NewService(pool, queue, resolver)

	srv := &http.Server{
		Addr: cfg.APIAddr,
		Handler: httpapi.New(httpapi.Deps{
			Config: cfg, Pool: pool, Auth: authSvc, Sources: srcSvc, Albums: albums.NewService(pool),
			Store: store, PublicDrive: publicDrive, Queue: queue, DriveFor: driveFor,
		}).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("api listening", "addr", cfg.APIAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
