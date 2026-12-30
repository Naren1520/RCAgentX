// Package jobs is a queue for work that should not hold up a request.
//
// A job is a row in Postgres, so adding one can be part of the same
// transaction as the change that caused it: either both happen or neither
// does, and no job is lost when a server stops. Workers in every instance of
// a service take jobs with FOR UPDATE SKIP LOCKED, so each job has one worker
// at a time. A job that fails is tried again later, waiting longer each time,
// and after its last attempt is kept as "dead" for a person to look at.
//
// Handlers can run more than once for the same job (a worker can stop after
// doing the work and before recording it), so they must be safe to repeat.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// Job is one piece of queued work.
type Job struct {
	ID       string
	Kind     string
	Payload  json.RawMessage
	Attempts int // including the one running now
	Max      int
}

// Handler does a job's work. Returning an error schedules another attempt;
// wrapping it with Permanent gives up at once.
type Handler func(ctx context.Context, job Job) error

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks an error that another attempt cannot fix (bad payload, the
// thing it was about no longer exists).
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err}
}

// Store is where jobs live. The Postgres implementation is the real one.
type Store interface {
	// Claim takes up to n jobs that are due, among kinds, and marks them running.
	Claim(ctx context.Context, kinds []string, n int) ([]Job, error)
	// Complete records success.
	Complete(ctx context.Context, id string) error
	// Retry puts the job back to run at runAt.
	Retry(ctx context.Context, id string, runAt time.Time, reason string) error
	// Bury marks the job dead: it will not run again.
	Bury(ctx context.Context, id string, reason string) error
}

// Backoff is how long to wait before attempt number attempts+1: 10s, 40s,
// 90s ... growing with the square of the attempts so far, capped at an hour.
func Backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	d := time.Duration(attempts*attempts) * 10 * time.Second
	if d > time.Hour {
		return time.Hour
	}
	return d
}

// Options tune a Worker. Zero values get sensible defaults.
type Options struct {
	// Poll is how often to look for due jobs. Default 5s.
	Poll time.Duration
	// Concurrency is how many jobs run at once in this process. Default 4.
	Concurrency int
	// Timeout is the longest one attempt may take. Default 1 minute. It must
	// stay well under the store's stale-lock time.
	Timeout time.Duration
	// OnDone is told how every attempt ended, for metrics.
	OnDone func(kind, outcome string, took time.Duration)
}

// Worker runs the jobs it has handlers for.
type Worker struct {
	store    Store
	opts     Options
	handlers map[string]Handler
	kinds    []string
	wake     chan struct{}
	now      func() time.Time
}

// NewWorker returns a worker with no handlers yet.
func NewWorker(store Store, opts Options) *Worker {
	if opts.Poll <= 0 {
		opts.Poll = 5 * time.Second
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if opts.Timeout <= 0 {
		opts.Timeout = time.Minute
	}
	return &Worker{store: store, opts: opts, handlers: map[string]Handler{}, wake: make(chan struct{}, 1), now: time.Now}
}

// Handle registers the handler for a kind of job. Call before Run.
func (w *Worker) Handle(kind string, h Handler) {
	if _, dup := w.handlers[kind]; dup {
		panic("jobs: two handlers for " + kind)
	}
	w.handlers[kind] = h
	w.kinds = append(w.kinds, kind)
}

// Wake asks the worker to look for jobs now instead of at the next poll.
// Call it after adding a job in this process.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx is cancelled, then waits for running jobs to finish.
func (w *Worker) Run(ctx context.Context) {
	if len(w.kinds) == 0 {
		return
	}
	t := time.NewTicker(w.opts.Poll)
	defer t.Stop()
	for {
		// Keep going while there is a full batch waiting.
		for ctx.Err() == nil && w.Drain(ctx) == w.opts.Concurrency {
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.wake:
		}
	}
}

// Drain claims one batch of due jobs, runs them and returns how many it took.
func (w *Worker) Drain(ctx context.Context) int {
	batch, err := w.store.Claim(ctx, w.kinds, w.opts.Concurrency)
	if err != nil {
		if ctx.Err() == nil {
			slog.ErrorContext(ctx, "jobs: could not claim work", "err", err)
		}
		return 0
	}
	var wg sync.WaitGroup
	for _, job := range batch {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.run(ctx, job)
		}()
	}
	wg.Wait()
	return len(batch)
}

func (w *Worker) run(ctx context.Context, job Job) {
	start := w.now()
	err := w.attempt(ctx, job)
	took := w.now().Sub(start)

	// Recording the result must survive a shutdown that began mid-job.
	rec, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	var perm permanent
	outcome := "done"
	var storeErr error
	switch {
	case err == nil:
		storeErr = w.store.Complete(rec, job.ID)
	case errors.As(err, &perm) || job.Attempts >= job.Max:
		outcome = "dead"
		slog.ErrorContext(ctx, "jobs: giving up on a job", "kind", job.Kind, "job_id", job.ID, "attempts", job.Attempts, "err", err)
		storeErr = w.store.Bury(rec, job.ID, clip(err.Error()))
	default:
		outcome = "retry"
		slog.WarnContext(ctx, "jobs: attempt failed; will try again", "kind", job.Kind, "job_id", job.ID, "attempts", job.Attempts, "err", err)
		storeErr = w.store.Retry(rec, job.ID, w.now().Add(Backoff(job.Attempts)), clip(err.Error()))
	}
	if storeErr != nil {
		// The job stays "running" and is picked up again once its lock is stale.
		slog.ErrorContext(ctx, "jobs: could not record how a job ended", "kind", job.Kind, "job_id", job.ID, "err", storeErr)
	}
	if w.opts.OnDone != nil {
		w.opts.OnDone(job.Kind, outcome, took)
	}
}

// attempt runs the handler with a time limit, turning a panic into an error.
func (w *Worker) attempt(ctx context.Context, job Job) (err error) {
	h, ok := w.handlers[job.Kind]
	if !ok {
		return Permanent(fmt.Errorf("no handler for %q", job.Kind))
	}
	ctx, cancel := context.WithTimeout(ctx, w.opts.Timeout)
	defer cancel()
	defer func() {
		if rec := recover(); rec != nil {
			slog.ErrorContext(ctx, "jobs: handler panicked", "kind", job.Kind, "job_id", job.ID, "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", rec)
		}
	}()
	return h(ctx, job)
}

// clip keeps stored error text short.
func clip(s string) string {
	const max = 500
	if len(s) <= max {
		return s
	}
	return s[:max]
}
