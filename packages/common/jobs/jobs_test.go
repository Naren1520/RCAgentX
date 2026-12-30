package jobs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fake is a Store that records what the worker told it.
type fake struct {
	mu      sync.Mutex
	queue   []Job
	done    []string
	retried map[string]time.Time
	buried  map[string]string
	failRec bool
}

func newFake(jobs ...Job) *fake {
	return &fake{queue: jobs, retried: map[string]time.Time{}, buried: map[string]string{}}
}

func (f *fake) Claim(_ context.Context, kinds []string, n int) ([]Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n > len(f.queue) {
		n = len(f.queue)
	}
	out := f.queue[:n]
	f.queue = f.queue[n:]
	return out, nil
}
func (f *fake) Complete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failRec {
		return errors.New("db down")
	}
	f.done = append(f.done, id)
	return nil
}
func (f *fake) Retry(_ context.Context, id string, at time.Time, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retried[id] = at
	return nil
}
func (f *fake) Bury(_ context.Context, id string, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buried[id] = reason
	return nil
}

func worker(f *fake) (*Worker, *[]string) {
	outcomes := &[]string{}
	var mu sync.Mutex
	w := NewWorker(f, Options{Concurrency: 2, Timeout: time.Second, OnDone: func(kind, outcome string, _ time.Duration) {
		mu.Lock()
		*outcomes = append(*outcomes, kind+":"+outcome)
		mu.Unlock()
	}})
	w.now = func() time.Time { return time.Unix(1_000, 0) }
	return w, outcomes
}

func TestASuccessfulJobIsCompleted(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "mail", Attempts: 1, Max: 3})
	w, outcomes := worker(f)
	w.Handle("mail", func(context.Context, Job) error { return nil })
	if n := w.Drain(context.Background()); n != 1 {
		t.Fatalf("drained %d", n)
	}
	if len(f.done) != 1 || (*outcomes)[0] != "mail:done" {
		t.Fatalf("done=%v outcomes=%v", f.done, *outcomes)
	}
}

func TestAFailedJobIsRetriedLaterThenBuried(t *testing.T) {
	boom := errors.New("provider is down")
	f := newFake(Job{ID: "first", Kind: "mail", Attempts: 2, Max: 3}, Job{ID: "last", Kind: "mail", Attempts: 3, Max: 3})
	w, _ := worker(f)
	w.Handle("mail", func(context.Context, Job) error { return boom })
	w.Drain(context.Background())

	if at, ok := f.retried["first"]; !ok || !at.Equal(time.Unix(1_000, 0).Add(Backoff(2))) {
		t.Fatalf("retry at %v, want now + %v", at, Backoff(2))
	}
	if reason, ok := f.buried["last"]; !ok || reason != boom.Error() {
		t.Fatalf("the last attempt must bury the job with its reason, got %q %v", reason, ok)
	}
}

func TestAPermanentErrorIsNotRetried(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "mail", Attempts: 1, Max: 8})
	w, _ := worker(f)
	w.Handle("mail", func(context.Context, Job) error { return Permanent(errors.New("bad payload")) })
	w.Drain(context.Background())
	if _, ok := f.buried["a"]; !ok || len(f.retried) != 0 {
		t.Fatalf("buried=%v retried=%v", f.buried, f.retried)
	}
}

func TestAPanicCountsAsAFailedAttempt(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "mail", Attempts: 1, Max: 3})
	w, _ := worker(f)
	w.Handle("mail", func(context.Context, Job) error { panic("nil map") })
	w.Drain(context.Background())
	if _, ok := f.retried["a"]; !ok {
		t.Fatal("a panicking handler must leave the job to be retried")
	}
}

func TestAHandlerThatHangsIsCutOff(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "mail", Attempts: 1, Max: 3})
	w, _ := worker(f)
	w.opts.Timeout = 20 * time.Millisecond
	w.Handle("mail", func(ctx context.Context, _ Job) error { <-ctx.Done(); return ctx.Err() })
	finished := make(chan struct{})
	go func() { w.Drain(context.Background()); close(finished) }()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the worker waited for a hung handler")
	}
	if _, ok := f.retried["a"]; !ok {
		t.Fatal("a timed-out job must be retried")
	}
}

func TestAJobWithNoHandlerIsBuried(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "unknown", Attempts: 1, Max: 3})
	w, _ := worker(f)
	w.Handle("mail", func(context.Context, Job) error { return nil })
	w.Drain(context.Background())
	if _, ok := f.buried["a"]; !ok {
		t.Fatal("want it buried")
	}
}

func TestResultIsRecordedEvenWhenShuttingDown(t *testing.T) {
	f := newFake(Job{ID: "a", Kind: "mail", Attempts: 1, Max: 3})
	w, _ := worker(f)
	ctx, cancel := context.WithCancel(context.Background())
	w.Handle("mail", func(context.Context, Job) error { cancel(); return nil })
	w.Drain(ctx)
	if len(f.done) != 1 {
		t.Fatal("a job that finished during shutdown was not recorded")
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	if Backoff(1) != 10*time.Second || Backoff(3) != 90*time.Second {
		t.Fatalf("Backoff(1)=%v Backoff(3)=%v", Backoff(1), Backoff(3))
	}
	if Backoff(1_000) != time.Hour {
		t.Fatalf("Backoff must be capped at an hour, got %v", Backoff(1_000))
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	f := newFake()
	w, _ := worker(f)
	w.Handle("mail", func(context.Context, Job) error { return nil })
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	w.Wake()
	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}
