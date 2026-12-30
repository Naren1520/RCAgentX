// Package breaker is a circuit breaker for calls to services we do not run.
//
// While a service keeps failing, calling it again only adds a timeout to every
// request of ours. The breaker counts failures in a row; after Threshold of
// them it "opens" and fails calls at once with ErrOpen. After Cooldown it lets
// one trial call through: success closes it again, failure reopens it.
package breaker

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrOpen is returned without calling the service while the breaker is open.
var ErrOpen = errors.New("breaker: circuit is open")

// State is what the breaker is doing right now.
type State int

const (
	Closed   State = iota // calls go through
	Open                  // calls fail at once
	HalfOpen              // one trial call is in flight
)

func (s State) String() string {
	switch s {
	case Open:
		return "open"
	case HalfOpen:
		return "half-open"
	default:
		return "closed"
	}
}

// Options tune a breaker. Zero values get sensible defaults.
type Options struct {
	// Threshold is how many failures in a row open the circuit. Default 5.
	Threshold int
	// Cooldown is how long it stays open before a trial call. Default 30s.
	Cooldown time.Duration
	// IsFailure decides whether an error counts against the service. The
	// default counts every error except a cancelled context: a caller going
	// away says nothing about the service's health.
	IsFailure func(error) bool
	// OnChange is told about every state change, for logs and metrics.
	OnChange func(name string, from, to State)
	// Now is the clock; tests replace it.
	Now func() time.Time
}

// Breaker guards one outside service. It is safe for concurrent use.
type Breaker struct {
	name string
	opts Options

	mu       sync.Mutex
	state    State
	failures int
	openedAt time.Time
}

// New returns a closed breaker. name appears in logs and metrics.
func New(name string, opts Options) *Breaker {
	if opts.Threshold <= 0 {
		opts.Threshold = 5
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = 30 * time.Second
	}
	if opts.IsFailure == nil {
		opts.IsFailure = func(err error) bool { return !errors.Is(err, context.Canceled) }
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Breaker{name: name, opts: opts}
}

// Name is the label given to New.
func (b *Breaker) Name() string { return b.name }

// State reports the current state, moving an expired open circuit to half-open.
func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == Open && b.opts.Now().Sub(b.openedAt) >= b.opts.Cooldown {
		return HalfOpen
	}
	return b.state
}

// Do runs fn unless the circuit is open, and records how it went.
func (b *Breaker) Do(ctx context.Context, fn func(context.Context) error) error {
	if err := b.allow(); err != nil {
		return err
	}
	err := fn(ctx)
	b.record(err)
	return err
}

func (b *Breaker) allow() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case Open:
		if b.opts.Now().Sub(b.openedAt) < b.opts.Cooldown {
			return ErrOpen
		}
		b.set(HalfOpen)
		return nil
	case HalfOpen:
		// One trial at a time; everyone else keeps failing fast.
		return ErrOpen
	default:
		return nil
	}
}

func (b *Breaker) record(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil || !b.opts.IsFailure(err) {
		// A cancelled trial proves nothing; let the next call try again.
		if err != nil && b.state == HalfOpen {
			b.state = Open
			b.openedAt = b.opts.Now().Add(-b.opts.Cooldown)
			return
		}
		if err == nil {
			b.failures = 0
			if b.state != Closed {
				b.set(Closed)
			}
		}
		return
	}
	b.failures++
	if b.state == HalfOpen || b.failures >= b.opts.Threshold {
		b.openedAt = b.opts.Now()
		if b.state != Open {
			b.set(Open)
		}
	}
}

// set changes state and reports it. The lock is held.
func (b *Breaker) set(to State) {
	from := b.state
	b.state = to
	if to == Closed {
		b.failures = 0
	}
	if b.opts.OnChange != nil && from != to {
		// Never call out while holding the lock.
		go b.opts.OnChange(b.name, from, to)
	}
}
