package breaker

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errBoom = errors.New("boom")

func fail(context.Context) error { return errBoom }
func ok(context.Context) error   { return nil }

func newTest(threshold int) (*Breaker, *time.Time) {
	now := time.Unix(1_000, 0)
	b := New("test", Options{Threshold: threshold, Cooldown: time.Minute, Now: func() time.Time { return now }})
	return b, &now
}

func TestOpensAfterThresholdFailuresInARow(t *testing.T) {
	b, _ := newTest(3)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		_ = b.Do(ctx, fail)
	}
	// A success in between resets the count.
	if err := b.Do(ctx, ok); err != nil {
		t.Fatalf("closed breaker refused a call: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := b.Do(ctx, fail); !errors.Is(err, errBoom) {
			t.Fatalf("call %d: got %v, want the service's error", i, err)
		}
	}
	called := false
	err := b.Do(ctx, func(context.Context) error { called = true; return nil })
	if !errors.Is(err, ErrOpen) || called {
		t.Fatalf("open breaker let a call through: err=%v called=%v", err, called)
	}
}

func TestTrialCallAfterCooldownClosesOrReopens(t *testing.T) {
	b, now := newTest(1)
	ctx := context.Background()
	_ = b.Do(ctx, fail)
	if b.State() != Open {
		t.Fatalf("state = %v, want open", b.State())
	}

	*now = now.Add(time.Minute)
	if err := b.Do(ctx, fail); !errors.Is(err, errBoom) {
		t.Fatalf("trial call was not made: %v", err)
	}
	if err := b.Do(ctx, ok); !errors.Is(err, ErrOpen) {
		t.Fatalf("a failed trial must reopen the circuit, got %v", err)
	}

	*now = now.Add(time.Minute)
	if err := b.Do(ctx, ok); err != nil {
		t.Fatalf("trial call failed: %v", err)
	}
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed after a good trial", b.State())
	}
}

func TestCancelledCallsDoNotCountAsFailures(t *testing.T) {
	b, _ := newTest(1)
	_ = b.Do(context.Background(), func(context.Context) error { return context.Canceled })
	if b.State() != Closed {
		t.Fatalf("a caller giving up opened the circuit")
	}
}

func TestOnlyOneTrialAtATime(t *testing.T) {
	b, now := newTest(1)
	ctx := context.Background()
	_ = b.Do(ctx, fail)
	*now = now.Add(time.Minute)

	inTrial := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- b.Do(ctx, func(context.Context) error { close(inTrial); <-release; return nil })
	}()
	<-inTrial
	if err := b.Do(ctx, ok); !errors.Is(err, ErrOpen) {
		t.Fatalf("second call during a trial: got %v, want ErrOpen", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
