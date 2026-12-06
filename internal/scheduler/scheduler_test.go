package scheduler

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func newTestRunner() *Runner {
	return New(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestRunsImmediatelyAndPeriodically(t *testing.T) {
	var n atomic.Int32
	r := newTestRunner()
	_ = r.Add(Job{Name: "x", Interval: 10 * time.Millisecond,
		Run: func(context.Context) error { n.Add(1); return nil }})

	ctx, cancel := context.WithCancel(context.Background())
	r.Start(ctx)
	time.Sleep(80 * time.Millisecond)
	cancel()
	r.Wait()

	if n.Load() < 3 {
		t.Fatalf("job hanya jalan %d kali", n.Load())
	}
}

func TestSurvivesPanic(t *testing.T) {
	var n atomic.Int32
	r := newTestRunner()
	_ = r.Add(Job{Name: "boom", Interval: 10 * time.Millisecond,
		Run: func(context.Context) error { n.Add(1); panic("x") }})

	ctx, cancel := context.WithCancel(context.Background())
	r.Start(ctx)
	time.Sleep(60 * time.Millisecond)
	cancel()
	r.Wait()

	if n.Load() < 2 {
		t.Fatalf("job berhenti setelah panic (%d)", n.Load())
	}
}

func TestAddValidation(t *testing.T) {
	if err := newTestRunner().Add(Job{Name: "", Interval: time.Second}); err == nil {
		t.Fatal("job tanpa nama harus ditolak")
	}
}
