// Package bus connects relay copies to each other.
//
// One copy needs nothing shared: the in-memory bus is the default. Several
// copies behind a load balancer share a Redis server, which carries messages
// between them and holds the list of laptops that are online anywhere.
//
// A bus is plumbing between trusted relay copies. It makes no access
// decisions: the gateway decides who may talk to whom before it publishes and
// again when it receives.
package bus

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrUnavailable means the shared bus cannot be reached right now.
	ErrUnavailable = errors.New("relay bus unavailable")
	// ErrBacklog means too many messages are already waiting to be sent.
	ErrBacklog = errors.New("relay bus backlog is full")
	// ErrClosed means the bus was used after Close.
	ErrClosed = errors.New("relay bus closed")
)

// Kind says what a message is for.
type Kind uint8

const (
	// Envelope is a protocol message travelling between a browser and a laptop.
	Envelope Kind = iota + 1
	// Presence is an envelope telling browsers a laptop went online or offline.
	Presence
	// Takeover tells the copies holding a laptop that a newer connection for
	// it exists; older connections must close.
	Takeover
)

// Direction is who a message is for.
type Direction uint8

const (
	// ToDevice reaches the copy holding one laptop of one account.
	ToDevice Direction = iota + 1
	// ToBrowsers reaches every copy holding a browser of one account.
	ToBrowsers
)

// Message is what one copy tells the others. UserID and DeviceID must be the
// ids the relay verified itself; they choose the channel.
type Message struct {
	Kind      Kind
	Direction Direction
	UserID    string
	DeviceID  string
	Online    bool   // Presence only
	Seq       uint64 // Takeover only: the claim of the connection taking over
	Data      []byte // Envelope and Presence: the envelope as JSON
}

// Claim is one live laptop connection. Seq orders the connections of one
// device across every copy: the higher one is newer.
type Claim struct {
	UserID   string
	DeviceID string
	ConnID   string
	Seq      uint64
}

// Sink receives what the bus has for this copy. Both functions are called
// from bus goroutines and must return quickly.
type Sink struct {
	// Receive is called for each message published by another copy for an
	// account or laptop this copy is watching.
	Receive func(Message)
	// Dropped is called when queued messages could not be sent.
	Dropped func(d Direction, count int, err error)
}

// Bus is one relay copy's connection to the others.
type Bus interface {
	// Name identifies the kind of bus for health output ("memory", "redis").
	Name() string

	// Start begins delivering to sink. Delivery stops when ctx ends or the
	// bus is closed.
	Start(ctx context.Context, sink Sink) error

	// WatchBrowsers and WatchDevice ask for messages addressed to an
	// account's browsers or to one laptop. They only record the wish and
	// never block; Sync waits until the bus has acted on it.
	WatchBrowsers(userID string)
	UnwatchBrowsers(userID string)
	WatchDevice(userID, deviceID string)
	UnwatchDevice(userID, deviceID string)
	// Sync waits, up to ctx, until earlier Watch calls are in effect.
	Sync(ctx context.Context)

	// Publish hands m to the other copies. For ToDevice it reports how many
	// copies were listening for that laptop, so zero means it is offline
	// everywhere. ToBrowsers messages may be queued; a later failure is
	// reported through Sink.Dropped.
	Publish(ctx context.Context, m Message) (listeners int, err error)

	// Claim records a new laptop connection as the live one and returns its
	// sequence number. The record expires after ttl unless refreshed.
	Claim(ctx context.Context, c Claim, ttl time.Duration) (seq uint64, err error)
	// Refresh keeps claims alive. The answer for a claim is false when a
	// newer connection has claimed the laptop.
	Refresh(ctx context.Context, claims []Claim, ttl time.Duration) (held []bool, err error)
	// Release gives claims up. The answer is false for a claim that was no
	// longer the live one, meaning the laptop is connected somewhere else.
	Release(ctx context.Context, claims []Claim) (held []bool, err error)
	// Online lists, for each account, its laptops connected to any copy.
	Online(ctx context.Context, userIDs []string) ([][]string, error)

	// Healthy reports whether the other copies can be reached.
	Healthy() bool
	// Close stops the bus and waits for its goroutines.
	Close() error
}

// Open returns the bus for a RELAY_BUS_URL value: in-memory when it is empty,
// Redis for a redis:// or rediss:// address.
func Open(url string) (Bus, error) {
	if url == "" {
		return NewMemory().Join(), nil
	}
	return NewRedis(url)
}
