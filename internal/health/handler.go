// Package health provides liveness and readiness endpoints.
package health

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// Pinger is satisfied by *database.DB.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handler serves health endpoints.
type Handler struct {
	db      Pinger
	log     *slog.Logger
	version string
	started time.Time
}

// NewHandler creates a health handler.
func NewHandler(db Pinger, log *slog.Logger, version string) *Handler {
	return &Handler{db: db, log: log, version: version, started: time.Now()}
}

type response struct {
	Status  string            `json:"status"`
	Version string            `json:"version"`
	Uptime  string            `json:"uptime,omitempty"`
	Time    time.Time         `json:"time"`
	Checks  map[string]string `json:"checks,omitempty"`
}

// Live reports that the process is running. It does not touch dependencies.
func (h *Handler) Live(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, response{
		Status:  "ok",
		Version: h.version,
		Uptime:  time.Since(h.started).Round(time.Second).String(),
		Time:    time.Now().UTC(),
	})
}

// Ready reports whether dependencies (PostgreSQL) are reachable.
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := response{
		Status:  "ok",
		Version: h.version,
		Time:    time.Now().UTC(),
		Checks:  map[string]string{"database": "ok"},
	}
	code := http.StatusOK

	if err := h.db.Ping(ctx); err != nil {
		h.log.WarnContext(r.Context(), "readiness check failed", slog.String("error", err.Error()))
		resp.Status = "unavailable"
		resp.Checks["database"] = "unavailable"
		code = http.StatusServiceUnavailable
	}

	write(w, code, resp)
}

func write(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
