// Package logger builds the application's structured logger.
package logger

import (
	"log/slog"
	"os"

	"nusacms/internal/config"
)

// New returns a slog.Logger writing to stdout in text or JSON format.
func New(cfg config.LogConfig, env string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.Level}

	var h slog.Handler
	if cfg.Format == "json" {
		h = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		h = slog.NewTextHandler(os.Stdout, opts)
	}

	return slog.New(h).With("service", "nusacms", "env", env)
}
