// Package scheduler menjalankan pekerjaan latar belakang berkala di dalam
// proses server (penerbitan terjadwal, dan nanti pembersihan sesi, dll.).
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const defaultTimeout = 30 * time.Second

// Job adalah satu pekerjaan berkala.
type Job struct {
	Name     string
	Interval time.Duration
	Timeout  time.Duration // 0 = 30 detik per eksekusi
	Run      func(ctx context.Context) error
}

// Runner menjalankan Job. Add hanya boleh dipanggil sebelum Start.
type Runner struct {
	log     *slog.Logger
	jobs    []Job
	wg      sync.WaitGroup
	started bool
}

func New(log *slog.Logger) *Runner { return &Runner{log: log} }

func (r *Runner) Add(j Job) error {
	if r.started {
		return errors.New("scheduler: Add dipanggil setelah Start")
	}
	if j.Name == "" || j.Run == nil || j.Interval <= 0 {
		return fmt.Errorf("scheduler: job %q tidak valid", j.Name)
	}
	r.jobs = append(r.jobs, j)
	return nil
}

// Start menjalankan tiap job di goroutine sendiri sampai ctx dibatalkan.
func (r *Runner) Start(ctx context.Context) {
	r.started = true
	for _, j := range r.jobs {
		if j.Timeout <= 0 {
			j.Timeout = defaultTimeout
		}
		r.wg.Add(1)
		go r.loop(ctx, j)
	}
}

// Wait menunggu semua job selesai setelah ctx dibatalkan.
func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) loop(ctx context.Context, j Job) {
	defer r.wg.Done()
	r.runOnce(ctx, j) // langsung sekali: mengejar jadwal saat server mati
	t := time.NewTicker(j.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.runOnce(ctx, j)
		}
	}
}

// runOnce berurutan per job (tidak pernah tumpang tindih) dan tahan panic.
func (r *Runner) runOnce(ctx context.Context, j Job) {
	jctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	defer func() {
		if rec := recover(); rec != nil {
			r.log.Error("job panic", "job", j.Name, "panic", fmt.Sprint(rec))
		}
	}()
	if err := j.Run(jctx); err != nil && ctx.Err() == nil {
		r.log.Error("job gagal", "job", j.Name, slog.Any("error", err))
	}
}
