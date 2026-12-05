// Package app is the composition root: it wires dependencies together.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nusacms/internal/config"
	"nusacms/internal/database"
	"nusacms/internal/health"
	"nusacms/internal/middleware"
)

// App holds the running application's dependencies.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	db     *database.DB
	server *http.Server
}

// New connects to the database and builds the HTTP server.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	db, err := database.Connect(ctx, cfg.Database, log)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}

	a := &App{cfg: cfg, log: log, db: db}

	a.server = &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           a.routes(),
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    cfg.HTTP.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	return a, nil
}

func (a *App) routes() http.Handler {
	r := chi.NewRouter()

	// Order matters: the logger wraps Recovery so it records the 500.
	r.Use(middleware.RequestID)
	r.Use(middleware.RequestLogger(a.log))
	r.Use(middleware.Recovery(a.log))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteJSONError(w, r, http.StatusNotFound, "not_found", "Resource not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteJSONError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})

	hh := health.NewHandler(a.db, a.log, config.Version)
	r.Get("/healthz", hh.Live)
	r.Get("/readyz", hh.Ready)

	// Placeholder until the public frontend exists (Phase 9).
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("NusaCMS " + config.Version + " is running\n"))
	})

	return r
}

// Run serves HTTP until ctx is cancelled, then shuts down gracefully.
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		a.log.Info("http server listening", slog.String("addr", a.cfg.HTTP.Addr))
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		a.log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	a.log.Info("http server stopped")
	return nil
}

// Close releases resources. Call after Run returns.
func (a *App) Close() {
	a.db.Close()
	a.log.Info("database connection closed")
}