package service

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// Worker is a background goroutine that retries transiently failed
// resolutions with exponential backoff, up to a configured maximum attempts.
type Worker struct {
	svc       *Service
	interval  time.Duration
	stopOnce  sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
	batchSize int
}

// NewWorker creates a background retry worker for the service.
func NewWorker(svc *Service, interval time.Duration) *Worker {
	return &Worker{
		svc:       svc,
		interval:  interval,
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
		batchSize: 20,
	}
}

// Start launches the worker loop in a goroutine.
func (w *Worker) Start() {
	go w.run()
}

// Stop signals the worker to terminate and waits for it to finish.
// Safe to call concurrently from multiple goroutines: only the first
// caller signals shutdown, but every caller blocks until the worker loop
// has actually exited, so repeated concurrent stops all return promptly.
func (w *Worker) Stop() {
	w.stopOnce.Do(func() {
		w.stopCh <- struct{}{}
	})
	<-w.doneCh
}

func (w *Worker) run() {
	defer close(w.doneCh)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.processDue()
		}
	}
}

// processDue claims due retry tasks and attempts to re-resolve them.
func (w *Worker) processDue() {
	ctx, cancel := context.WithTimeout(context.Background(), w.svc.cfg.ResolutionTimeout)
	defer cancel()

	tasks, err := w.svc.store.DueTasks(ctx, w.batchSize)
	if err != nil {
		log.Printf("worker: failed to list due tasks: %v", err)
		return
	}
	for _, task := range tasks {
		w.retryOne(ctx, task)
	}
}

func (w *Worker) retryOne(ctx context.Context, task model.ResolutionTask) {
	req, err := w.svc.store.GetResolutionByID(ctx, task.RequestID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Request vanished; drop the orphan task.
			_ = w.svc.store.DropTask(ctx, task.RequestID)
			return
		}
		return
	}
	// Terminal states (resolved/conflicted) need no retry; clean up the task.
	if model.StatusIsTerminal(req.Status) {
		_ = w.svc.store.DropTask(ctx, task.RequestID)
		return
	}
	if task.Attempts >= task.MaxAttempts {
		// Exhausted attempts: leave in failed state and drop the task.
		_ = w.svc.store.DropTask(ctx, task.RequestID)
		return
	}
	// Re-run resolution with a fresh per-task timeout.
	rctx, rcancel := context.WithTimeout(ctx, w.svc.cfg.ResolutionTimeout)
	defer rcancel()
	if err := w.svc.resolveWithTimeout(rctx, req.ID, recoverRequirements(req.ManifestJSON)); err != nil {
		_ = w.svc.store.BumpTask(ctx, task.ID, w.svc.cfg.RetryBackoff, err.Error())
		return
	}
	// Success: terminal state reached; drop the task.
	_ = w.svc.store.DropTask(ctx, task.RequestID)
}
