package bus

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// busKind lets the same tests run against the in-memory bus and, when
// RELAY_TEST_REDIS_URL is set, against a real Redis server.
type busKind struct {
	join func(t *testing.T) Bus
	// settle gives a real server a moment to act on a new subscription.
	settle func()
}

func eachBus(t *testing.T, run func(t *testing.T, k busKind)) {
	t.Run("memory", func(t *testing.T) {
		m := NewMemory()
		run(t, busKind{join: func(*testing.T) Bus { return m.Join() }, settle: func() {}})
	})
	url := os.Getenv("RELAY_TEST_REDIS_URL")
	if url == "" {
		return
	}
	t.Run("redis", func(t *testing.T) {
		run(t, busKind{
			join: func(t *testing.T) Bus {
				b, err := NewRedis(url)
				if err != nil {
					t.Fatal(err)
				}
				return b
			},
			settle: func() { time.Sleep(150 * time.Millisecond) },
		})
	})
}

// node is one started copy that records what it receives.
type node struct {
	Bus
	inbox chan Message
}

func startNode(t *testing.T, k busKind) *node {
	t.Helper()
	n := &node{Bus: k.join(t), inbox: make(chan Message, 16)}
	if err := n.Start(t.Context(), Sink{Receive: func(m Message) { n.inbox <- m }}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close() })
	if !n.Healthy() {
		t.Fatal("bus is not reachable")
	}
	return n
}

func (n *node) next(t *testing.T) Message {
	t.Helper()
	select {
	case m := <-n.inbox:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no message arrived")
		return Message{}
	}
}

func (n *node) quiet(t *testing.T) {
	t.Helper()
	select {
	case m := <-n.inbox:
		t.Fatalf("unexpected message: %+v", m)
	case <-time.After(200 * time.Millisecond):
	}
}

// A message reaches only the copies watching that exact account and laptop,
// and never the copy that sent it.
func TestPublishReachesOnlyWatchers(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		ctx := t.Context()
		alice, bob, laptop := uuid.NewString(), uuid.NewString(), uuid.NewString()
		a, b := startNode(t, k), startNode(t, k)

		b.WatchDevice(alice, laptop)
		b.WatchBrowsers(alice)
		a.WatchBrowsers(alice)
		a.Sync(ctx)
		b.Sync(ctx)
		k.settle()

		// To Alice's laptop: delivered to the copy holding it.
		n, err := a.Publish(ctx, Message{Kind: Envelope, Direction: ToDevice, UserID: alice, DeviceID: laptop, Data: []byte(`{"n":1}`)})
		if err != nil || n != 1 {
			t.Fatalf("want 1 listener, got %d, %v", n, err)
		}
		got := b.next(t)
		if got.Kind != Envelope || got.Direction != ToDevice || got.UserID != alice || got.DeviceID != laptop || string(got.Data) != `{"n":1}` {
			t.Fatalf("wrong message: %+v", got)
		}

		// Bob naming Alice's laptop: a different channel, nobody listens.
		n, err = a.Publish(ctx, Message{Kind: Envelope, Direction: ToDevice, UserID: bob, DeviceID: laptop, Data: []byte(`{}`)})
		if err != nil || n != 0 {
			t.Fatalf("want 0 listeners for another account, got %d, %v", n, err)
		}
		b.quiet(t)

		// To Alice's browsers: delivered to the other copy, not echoed back.
		if _, err := b.Publish(ctx, Message{Kind: Presence, Direction: ToBrowsers, UserID: alice, DeviceID: laptop, Online: true, Data: []byte(`{"n":2}`)}); err != nil {
			t.Fatal(err)
		}
		got = a.next(t)
		if got.Kind != Presence || got.Direction != ToBrowsers || got.UserID != alice || got.DeviceID != laptop || !got.Online {
			t.Fatalf("wrong message: %+v", got)
		}
		b.quiet(t)

		// To Bob's browsers: nobody is watching Bob.
		if _, err := b.Publish(ctx, Message{Kind: Envelope, Direction: ToBrowsers, UserID: bob, DeviceID: laptop, Data: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		a.quiet(t)

		// After unwatching, the laptop counts as offline everywhere.
		b.UnwatchDevice(alice, laptop)
		b.Sync(ctx)
		k.settle()
		n, err = a.Publish(ctx, Message{Kind: Envelope, Direction: ToDevice, UserID: alice, DeviceID: laptop, Data: []byte(`{}`)})
		if err != nil || n != 0 {
			t.Fatalf("want 0 listeners after unwatch, got %d, %v", n, err)
		}
	})
}

// A takeover notice carries the newer connection's sequence to the copy
// holding the older one.
func TestTakeoverReachesTheOtherCopy(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		ctx := t.Context()
		alice, laptop := uuid.NewString(), uuid.NewString()
		a, b := startNode(t, k), startNode(t, k)
		a.WatchDevice(alice, laptop)
		b.WatchDevice(alice, laptop)
		a.Sync(ctx)
		b.Sync(ctx)
		k.settle()

		if _, err := b.Publish(ctx, Message{Kind: Takeover, Direction: ToDevice, UserID: alice, DeviceID: laptop, Seq: 42}); err != nil {
			t.Fatal(err)
		}
		if got := a.next(t); got.Kind != Takeover || got.Seq != 42 || got.UserID != alice || got.DeviceID != laptop {
			t.Fatalf("wrong message: %+v", got)
		}
		b.quiet(t)
	})
}

// The newest claim on a laptop wins on every copy, and presence follows it.
func TestClaimsOrderConnections(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		ctx := t.Context()
		alice, bob, laptop := uuid.NewString(), uuid.NewString(), uuid.NewString()
		a, b := startNode(t, k), startNode(t, k)
		ttl := 30 * time.Second

		first := Claim{UserID: alice, DeviceID: laptop, ConnID: "first"}
		var err error
		if first.Seq, err = a.Claim(ctx, first, ttl); err != nil || first.Seq == 0 {
			t.Fatalf("claim: %d, %v", first.Seq, err)
		}
		online := func(n Bus) [][]string {
			t.Helper()
			lists, err := n.Online(ctx, []string{alice, bob})
			if err != nil {
				t.Fatal(err)
			}
			return lists
		}
		if got := online(b); !slices.Equal(got[0], []string{laptop}) || len(got[1]) != 0 {
			t.Fatalf("the other copy should see alice's laptop only under alice: %v", got)
		}

		second := Claim{UserID: alice, DeviceID: laptop, ConnID: "second"}
		if second.Seq, err = b.Claim(ctx, second, ttl); err != nil || second.Seq <= first.Seq {
			t.Fatalf("a later claim must have a higher sequence: %d then %d, %v", first.Seq, second.Seq, err)
		}

		// The older connection learns it lost, and cannot take the laptop offline.
		if held, err := a.Refresh(ctx, []Claim{first}, ttl); err != nil || held[0] {
			t.Fatalf("older claim must lose on refresh: %v, %v", held, err)
		}
		if held, err := a.Release(ctx, []Claim{first}); err != nil || held[0] {
			t.Fatalf("older claim must not release the newer one: %v, %v", held, err)
		}
		if got := online(a); !slices.Equal(got[0], []string{laptop}) {
			t.Fatalf("laptop should still be online: %v", got)
		}

		if held, err := b.Refresh(ctx, []Claim{second}, ttl); err != nil || !held[0] {
			t.Fatalf("newer claim must hold: %v, %v", held, err)
		}
		if held, err := b.Release(ctx, []Claim{second}); err != nil || !held[0] {
			t.Fatalf("newer claim must release: %v, %v", held, err)
		}
		if got := online(a); len(got[0]) != 0 {
			t.Fatalf("laptop should be offline: %v", got)
		}
	})
}

// A claim nobody refreshes disappears, which is how a dead copy's laptops go
// offline. A refresh after that puts it back, which is how a copy recovers
// from a bus that lost its data.
func TestUnrefreshedClaimExpires(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		ctx := t.Context()
		alice, laptop := uuid.NewString(), uuid.NewString()
		a, b := startNode(t, k), startNode(t, k)

		c := Claim{UserID: alice, DeviceID: laptop, ConnID: "c1"}
		var err error
		if c.Seq, err = a.Claim(ctx, c, 300*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
		if held, err := a.Refresh(ctx, []Claim{c}, 300*time.Millisecond); err != nil || !held[0] {
			t.Fatalf("refresh: %v, %v", held, err)
		}
		time.Sleep(200 * time.Millisecond)
		if lists, err := b.Online(ctx, []string{alice}); err != nil || len(lists[0]) != 1 {
			t.Fatalf("a refreshed claim must still be listed: %v, %v", lists, err)
		}
		time.Sleep(400 * time.Millisecond)
		if lists, err := b.Online(ctx, []string{alice}); err != nil || len(lists[0]) != 0 {
			t.Fatalf("an expired claim must not be listed: %v, %v", lists, err)
		}
		if held, err := a.Refresh(ctx, []Claim{c}, time.Minute); err != nil || !held[0] {
			t.Fatalf("refresh after expiry must restore the claim: %v, %v", held, err)
		}
		if lists, err := b.Online(ctx, []string{alice}); err != nil || len(lists[0]) != 1 {
			t.Fatalf("restored claim must be listed: %v, %v", lists, err)
		}
		if _, err := a.Release(ctx, []Claim{c}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestMemoryDownFailsWithoutDelivering(t *testing.T) {
	m := NewMemory()
	k := busKind{join: func(*testing.T) Bus { return m.Join() }, settle: func() {}}
	a, b := startNode(t, k), startNode(t, k)
	b.WatchDevice("u", "d")

	m.SetDown(true)
	if a.Healthy() {
		t.Fatal("a down bus must not report healthy")
	}
	if _, err := a.Publish(t.Context(), Message{Kind: Envelope, Direction: ToDevice, UserID: "u", DeviceID: "d"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if _, err := a.Claim(t.Context(), Claim{UserID: "u", DeviceID: "d", ConnID: "c"}, time.Minute); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	b.quiet(t)

	m.SetDown(false)
	if n, err := a.Publish(t.Context(), Message{Kind: Envelope, Direction: ToDevice, UserID: "u", DeviceID: "d"}); err != nil || n != 1 {
		t.Fatalf("want delivery after recovery, got %d, %v", n, err)
	}
}

func TestOpenPicksTheBus(t *testing.T) {
	b, err := Open("")
	if err != nil || b.Name() != "memory" {
		t.Fatalf("empty URL must give the in-memory bus: %v, %v", b, err)
	}
	_ = b.Close()

	// A bad address is refused without repeating it: it can hold a password.
	const secret = "s3cret-pass"
	_, err = Open("http://:" + secret + "@host:6379")
	if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "host") {
		t.Fatalf("want an error that does not repeat the address, got %v", err)
	}
}

// With no server behind it, the Redis bus reports unhealthy and fails fast
// instead of making callers wait.
func TestRedisUnreachableFailsFast(t *testing.T) {
	b, err := NewRedis("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	dropped := make(chan error, 1)
	if err := b.Start(t.Context(), Sink{Dropped: func(_ Direction, _ int, err error) { dropped <- err }}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if b.Healthy() {
		t.Fatal("must not be healthy without a server")
	}

	b.WatchBrowsers("u")
	start := time.Now()
	b.Sync(context.Background())
	if _, err := b.Publish(t.Context(), Message{Kind: Envelope, Direction: ToDevice, UserID: "u", DeviceID: "d"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if _, err := b.Claim(t.Context(), Claim{UserID: "u", DeviceID: "d", ConnID: "c"}, time.Minute); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if _, err := b.Online(t.Context(), []string{"u"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("calls on a dead bus took %v", took)
	}
	if err := b.Close(); err != nil && !errors.Is(err, context.Canceled) {
		t.Logf("close: %v", err)
	}
}
