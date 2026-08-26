package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/config"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"github.com/vance1852/novatrial-control-plane/internal/httpapi"
	"github.com/vance1852/novatrial-control-plane/internal/service"
	"github.com/vance1852/novatrial-control-plane/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DatabasePath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(cfg.DatabasePath), 0o755); err != nil {
			return err
		}
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(rootCtx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()
	source := clock.System{}
	authService, err := auth.NewService(db, source, cfg.SessionTTL)
	if err != nil {
		return err
	}
	if err := authService.Bootstrap(rootCtx, "bootstrap-manager", cfg.BootstrapManagerEmail, cfg.BootstrapManagerPassword, auth.RoleTrialManager); err != nil {
		return err
	}
	if err := authService.Bootstrap(rootCtx, "bootstrap-reviewer", cfg.BootstrapReviewerEmail, cfg.BootstrapReviewerPassword, auth.RoleQualityReviewer); err != nil {
		return err
	}
	operations, err := service.New(db, source)
	if err != nil {
		return err
	}
	jobWorker, err := worker.New(db, source, worker.Config{
		PollInterval: cfg.WorkerPollInterval,
		Lease:        cfg.WorkerLease,
		Logger:       logger,
		Handlers: map[string]worker.Handler{
			"carrier_ack":     worker.CarrierAcknowledgementHandler(db),
			"session_cleanup": worker.SessionCleanupHandler(authService),
		},
	})
	if err != nil {
		return err
	}
	if err := worker.Schedule(rootCtx, db, "session_cleanup", "global", []byte("{}"), cfg.WorkerAttempts, source.Now()); err != nil {
		return err
	}
	go func() {
		if err := jobWorker.Run(rootCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("worker stopped", "error", err)
		}
	}()
	go scheduleSessionCleanup(rootCtx, logger, db, source, cfg)
	server := &http.Server{Addr: cfg.Address, Handler: httpapi.New(authService, operations, db, logger), ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case <-rootCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func scheduleSessionCleanup(ctx context.Context, logger *slog.Logger, db *database.Database, source clock.Clock, cfg config.Config) {
	ticker := time.NewTicker(cfg.SessionCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := worker.Schedule(ctx, db, "session_cleanup", "global", []byte("{}"), cfg.WorkerAttempts, source.Now()); err != nil {
				logger.Error("schedule session cleanup", "error", err)
			}
		}
	}
}
