package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"rcagentx/apps/relay/internal/bus"
	"rcagentx/packages/common/protocol"
	"rcagentx/packages/common/voicegrant"
)

// busKind lets the same tests run with the in-process bus and, when
// RELAY_TEST_REDIS_URL is set, with a real Redis server between the copies.
type busKind struct {
	join func(t *testing.T) bus.Bus
	// settle gives a real server a moment to act on a new subscription.
	settle func()
	mem    *bus.Memory // nil with Redis
}

func eachBus(t *testing.T, run func(t *testing.T, k busKind)) {
	t.Run("memory", func(t *testing.T) {
		m := bus.NewMemory()
		run(t, busKind{join: func(*testing.T) bus.Bus { return m.Join() }, settle: func() {}, mem: m})
	})
	url := os.Getenv("RELAY_TEST_REDIS_URL")
	if url == "" {
		return
	}
	t.Run("redis", func(t *testing.T) {
		run(t, busKind{
			join: func(t *testing.T) bus.Bus {
				b, err := bus.NewRedis(url)
				if err != nil {
					t.Fatal(err)
				}
				return b
			},
			settle: func() { time.Sleep(150 * time.Millisecond) },
		})
	})
}

// relayCopy is one relay process: its own hub, server and bus connection.
type relayCopy struct {
	*harness
	hub    *Hub
	settle func()
	// crash stops the copy the way a killed process stops: without telling
	// the bus anything.
	crash func()
}

func startCopy(t *testing.T, k busKind, v TokenVerifier, d DeviceAuth, tune func(*Hub, *Server)) *relayCopy {
	t.Helper()
	b := k.join(t)
	hub := NewSharedHub(b)
	hub.beat = 50 * time.Millisecond
	gw := NewServer(hub, v, d, []string{"http://app.test"})
	if tune != nil {
		tune(hub, gw)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := hub.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	if _, healthy := hub.BusStatus(); !healthy {
		cancel()
		t.Fatal("bus is not reachable")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		hub.Run(ctx)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws/browser", gw.HandleBrowser)
	mux.HandleFunc("/ws/device", gw.HandleDevice)
	srv := httptest.NewServer(mux)

	var once sync.Once
	stop := func(graceful bool) {
		once.Do(func() {
			if !graceful {
				_ = b.Close()
			}
			cancel()
			<-done
			_ = b.Close()
			srv.Close()
		})
	}
	t.Cleanup(func() { stop(true) })
	return &relayCopy{
		harness: &harness{t: t, url: "ws" + strings.TrimPrefix(srv.URL, "http")},
		hub:     hub,
		settle:  k.settle,
		crash:   func() { stop(false) },
	}
}

// laptop connects a daemon and waits until other copies can reach it.
func (c *relayCopy) laptop(token string) *websocket.Conn {
	c.t.Helper()
	ws := c.device(token)
	c.settle()
	return ws
}

// tab connects a browser and returns the laptops it was told are online.
func (c *relayCopy) tab(token string) (*websocket.Conn, []string) {
	c.t.Helper()
	ws := c.browser(token)
	ok := recv(c.t, ws)
	if ok.Type != protocol.TypeAuthOK {
		c.t.Fatalf("want auth.ok, got %s", ok.Type)
	}
	var p protocol.AuthOKPayload
	if err := json.Unmarshal(ok.Payload, &p); err != nil {
		c.t.Fatal(err)
	}
	c.settle()
	return ws, p.Online
}

func wantPresence(t *testing.T, ws *websocket.Conn, deviceID string, online bool) {
	t.Helper()
	env := recv(t, ws)
	var p protocol.PresencePayload
	_ = json.Unmarshal(env.Payload, &p)
	if env.Type != protocol.TypePresence || env.DeviceID != deviceID || p.Online != online {
		t.Fatalf("want presence %s online=%v, got %s %s %s", deviceID, online, env.Type, env.DeviceID, env.Payload)
	}
}

func wantError(t *testing.T, ws *websocket.Conn, id, code string) {
	t.Helper()
	env := recv(t, ws)
	var p protocol.ErrorPayload
	_ = json.Unmarshal(env.Payload, &p)
	if env.Type != protocol.TypeError || env.ID != id || p.Code != code {
		t.Fatalf("want error %s for %s, got %s %s %s", code, id, env.Type, env.ID, env.Payload)
	}
}

// wantDropped waits for the relay to end the connection. The close code is
// not checked: the relay cancels the read before its close frame is written,
// so the peer usually sees the connection drop without one.
func wantDropped(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatal("the relay did not close the connection")
			}
			return
		}
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func counterValue(c prometheus.Counter) float64 {
	var m dto.Metric
	_ = c.Write(&m)
	return m.GetCounter().GetValue()
}

// A browser on one copy and its laptop on another talk both ways, and the
// browser sees laptops come and go wherever they connect.
func TestCopiesDeliverBothWaysAndSharePresence(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice := uuid.New()
		v := fakeVerifier{"alice-jwt": alice}
		d := fakeDevices{
			"rcd_one": {DeviceID: "dev-one-" + alice.String(), UserID: alice.String()},
			"rcd_two": {DeviceID: "dev-two-" + alice.String(), UserID: alice.String()},
		}
		one, two := d["rcd_one"].DeviceID, d["rcd_two"].DeviceID
		a, b := startCopy(t, k, v, d, nil), startCopy(t, k, v, d, nil)

		laptop := b.laptop("rcd_one")
		tab, online := a.tab("alice-jwt")
		if len(online) != 1 || online[0] != one {
			t.Fatalf("the browser should see the laptop on the other copy, got %v", online)
		}

		// Browser on A -> laptop on B.
		send(t, tab, protocol.TypeSessionsList, "r1", one, nil)
		if got := recv(t, laptop); got.Type != protocol.TypeSessionsList || got.ID != "r1" {
			t.Fatalf("laptop should receive the request, got %+v", got)
		}
		// Laptop on B -> browser on A, stamped with the real device id even
		// when the daemon claims another one.
		send(t, laptop, protocol.TypeSessionsListResult, "r1", two, protocol.SessionsListResult{})
		if got := recv(t, tab); got.Type != protocol.TypeSessionsListResult || got.ID != "r1" || got.DeviceID != one {
			t.Fatalf("browser should get the reply stamped %s, got %+v", one, got)
		}

		// A second laptop connecting to the other copy shows up live.
		second := b.laptop("rcd_two")
		wantPresence(t, tab, two, true)
		_ = second.Close(websocket.StatusNormalClosure, "")
		wantPresence(t, tab, two, false)

		// And it is really gone: the browser is told so when it tries.
		send(t, tab, protocol.TypeSessionsList, "r2", two, nil)
		wantError(t, tab, "r2", "device_offline")

		// A browser opened now, on either copy, sees only the first laptop.
		for _, c := range []*relayCopy{a, b} {
			if _, online := c.tab("alice-jwt"); len(online) != 1 || online[0] != one {
				t.Fatalf("want only %s online, got %v", one, online)
			}
		}
	})
}

// Another account's browser on another copy can neither reach a laptop nor
// see anything it sends.
func TestCopiesKeepAccountsApart(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice, bob := uuid.New(), uuid.New()
		v := fakeVerifier{"alice-jwt": alice, "bob-jwt": bob}
		dev := "dev-" + alice.String()
		d := fakeDevices{"rcd_alice": {DeviceID: dev, UserID: alice.String()}}
		a, b := startCopy(t, k, v, d, nil), startCopy(t, k, v, d, nil)

		laptop := b.laptop("rcd_alice")
		aliceTab, _ := a.tab("alice-jwt")
		bobTab, online := a.tab("bob-jwt")
		if len(online) != 0 {
			t.Fatalf("bob must not see alice's laptop, got %v", online)
		}
		// Bob also has a browser on the copy that holds Alice's laptop.
		bobNear, online := b.tab("bob-jwt")
		if len(online) != 0 {
			t.Fatalf("bob must not see alice's laptop, got %v", online)
		}

		// Bob names Alice's device id: offline as far as he can tell.
		send(t, bobTab, protocol.TypeSessionPrompt, "b1", dev, protocol.SessionPrompt{Text: "rm -rf"})
		wantError(t, bobTab, "b1", "device_offline")
		send(t, bobNear, protocol.TypeSessionPrompt, "b2", dev, protocol.SessionPrompt{Text: "rm -rf"})
		wantError(t, bobNear, "b2", "device_offline")

		// The next thing the laptop receives is Alice's request, so neither
		// of Bob's prompts was delivered.
		send(t, aliceTab, protocol.TypeAgentsList, "a1", dev, nil)
		if got := recv(t, laptop); got.Type != protocol.TypeAgentsList || got.ID != "a1" {
			t.Fatalf("bob's message leaked to alice's laptop: %+v", got)
		}

		// The laptop's output reaches Alice only.
		send(t, laptop, protocol.TypeSessionUpdated, "", "", protocol.Session{ID: "private"})
		if got := recv(t, aliceTab); got.Type != protocol.TypeSessionUpdated || got.DeviceID != dev {
			t.Fatalf("alice should get her laptop's update, got %+v", got)
		}
		// The next thing each of Bob's browsers receives is the answer to
		// its own request, so Alice's update never reached him.
		k.settle()
		send(t, bobTab, protocol.TypeSessionsList, "b3", dev, nil)
		wantError(t, bobTab, "b3", "device_offline")
		send(t, bobNear, protocol.TypeSessionsList, "b4", dev, nil)
		wantError(t, bobNear, "b4", "device_offline")
	})
}

// A voice grant keeps its one-laptop limit when the laptops are on another copy.
func TestVoiceGrantScopeHoldsAcrossCopies(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice := uuid.New()
		signer, err := voicegrant.NewSigner(strings.Repeat("k", 32))
		if err != nil {
			t.Fatal(err)
		}
		v := GrantVerifier{Users: fakeVerifier{}, Grants: signer}
		one, two := "dev-one-"+alice.String(), "dev-two-"+alice.String()
		d := fakeDevices{
			"rcd_one": {UserID: alice.String(), DeviceID: one},
			"rcd_two": {UserID: alice.String(), DeviceID: two},
		}
		a, b := startCopy(t, k, v, d, nil), startCopy(t, k, v, d, nil)
		laptopOne, laptopTwo := b.laptop("rcd_one"), b.laptop("rcd_two")

		grant, _ := signer.Sign(alice.String(), one, time.Minute)
		voice := a.dial("/ws/browser", nil)
		send(t, voice, protocol.TypeAuth, "a1", "", protocol.AuthPayload{Token: grant})
		ok := recv(t, voice)
		if ok.Type != protocol.TypeAuthOK || strings.Contains(string(ok.Payload), two) || !strings.Contains(string(ok.Payload), one) {
			t.Fatalf("auth.ok should list only %s: %s %s", one, ok.Type, ok.Payload)
		}
		k.settle()

		send(t, voice, protocol.TypeSessionsList, "r1", one, nil)
		if env := recv(t, laptopOne); env.Type != protocol.TypeSessionsList || env.ID != "r1" {
			t.Fatalf("its own laptop should get the request, got %s", env.Type)
		}
		send(t, voice, protocol.TypeSessionsList, "r2", two, nil)
		wantError(t, voice, "r2", "forbidden")

		// The other laptop's messages are not shown: the next thing the
		// voice agent sees comes from its own laptop.
		send(t, laptopTwo, protocol.TypeSessionUpdated, "", "", protocol.Session{ID: "other"})
		k.settle()
		send(t, laptopOne, protocol.TypeSessionUpdated, "", "", protocol.Session{ID: "mine"})
		if env := recv(t, voice); env.DeviceID != one || !strings.Contains(string(env.Payload), "mine") {
			t.Fatalf("voice agent saw a message from %q: %s", env.DeviceID, env.Payload)
		}
	})
}

// When a laptop reconnects and lands on another copy, the older connection is
// closed there and the laptop stays online throughout.
func TestNewerLaptopConnectionWinsAcrossCopies(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice := uuid.New()
		v := fakeVerifier{"alice-jwt": alice}
		dev := "dev-" + alice.String()
		d := fakeDevices{"rcd_alice": {DeviceID: dev, UserID: alice.String()}}
		a, b := startCopy(t, k, v, d, nil), startCopy(t, k, v, d, nil)

		older := a.laptop("rcd_alice")
		tab, _ := a.tab("alice-jwt")
		newer := b.laptop("rcd_alice")

		wantDropped(t, older)
		eventually(t, "the older copy to drop the connection", func() bool {
			devices, _ := a.hub.Counts()
			return devices == 0
		})
		if devices, _ := b.hub.Counts(); devices != 1 {
			t.Fatalf("the newer copy should hold the laptop, has %d", devices)
		}

		// The browser hears that the laptop is online (again), never that it
		// went offline, and its next request reaches the newer connection.
		wantPresence(t, tab, dev, true)
		send(t, tab, protocol.TypeSessionsList, "r1", dev, nil)
		if got := recv(t, newer); got.Type != protocol.TypeSessionsList || got.ID != "r1" {
			t.Fatalf("the newer connection should receive the request, got %+v", got)
		}
		send(t, newer, protocol.TypeSessionsListResult, "r1", "", protocol.SessionsListResult{})
		if got := recv(t, tab); got.Type != protocol.TypeSessionsListResult || got.ID != "r1" {
			t.Fatalf("the browser saw something else first (a stray offline notice?): %+v", got)
		}

		// Reconnecting back to the first copy takes over again.
		newest := a.laptop("rcd_alice")
		wantDropped(t, newer)
		wantPresence(t, tab, dev, true)
		send(t, tab, protocol.TypeSessionsList, "r2", dev, nil)
		if got := recv(t, newest); got.ID != "r2" {
			t.Fatalf("the newest connection should receive the request, got %+v", got)
		}
		if _, online := b.tab("alice-jwt"); len(online) != 1 {
			t.Fatalf("the laptop should be listed once, got %v", online)
		}
	})
}

// revocable is a device store whose devices can be revoked mid-test.
type revocable struct {
	fakeDevices
	revoked atomic.Bool
}

func (r *revocable) Touch(context.Context, string) (bool, error) { return !r.revoked.Load(), nil }

// Revoking a laptop closes it on the copy that holds it, and browsers on
// other copies see it go offline and can no longer reach it.
func TestRevokedLaptopIsClosedOnItsCopy(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice := uuid.New()
		v := fakeVerifier{"alice-jwt": alice}
		dev := "dev-" + alice.String()
		d := &revocable{fakeDevices: fakeDevices{"rcd_alice": {DeviceID: dev, UserID: alice.String()}}}
		fast := func(_ *Hub, s *Server) { s.revalidateEvery = 30 * time.Millisecond }
		a, b := startCopy(t, k, v, d, fast), startCopy(t, k, v, d, fast)

		laptop := b.laptop("rcd_alice")
		tab, online := a.tab("alice-jwt")
		if len(online) != 1 {
			t.Fatalf("laptop should be online, got %v", online)
		}

		d.revoked.Store(true)
		wantDropped(t, laptop)
		wantPresence(t, tab, dev, false)
		send(t, tab, protocol.TypeSessionsList, "r1", dev, nil)
		wantError(t, tab, "r1", "device_offline")
		if _, online := a.tab("alice-jwt"); len(online) != 0 {
			t.Fatalf("a revoked laptop must not be listed, got %v", online)
		}
	})
}

// A copy that dies without saying anything takes its laptops offline for
// browsers on the surviving copies once its presence records run out.
func TestDeadCopyLaptopsGoOffline(t *testing.T) {
	eachBus(t, func(t *testing.T, k busKind) {
		alice := uuid.New()
		v := fakeVerifier{"alice-jwt": alice}
		dev := "dev-" + alice.String()
		d := fakeDevices{"rcd_alice": {DeviceID: dev, UserID: alice.String()}}
		short := func(h *Hub, _ *Server) { h.ttl = 400 * time.Millisecond }
		a, b := startCopy(t, k, v, d, short), startCopy(t, k, v, d, short)

		b.laptop("rcd_alice")
		tab, online := a.tab("alice-jwt")
		if len(online) != 1 {
			t.Fatalf("laptop should be online, got %v", online)
		}
		// Several heartbeats pass and the laptop stays listed.
		time.Sleep(600 * time.Millisecond)
		if _, online := a.tab("alice-jwt"); len(online) != 1 {
			t.Fatalf("a live copy must keep its laptop listed, got %v", online)
		}

		b.crash()
		wantPresence(t, tab, dev, false)
		if _, online := a.tab("alice-jwt"); len(online) != 0 {
			t.Fatalf("a dead copy's laptop must not be listed, got %v", online)
		}
	})
}

// While the bus is down, a browser and laptop on the same copy keep working,
// failures to reach other copies are counted, and everything recovers by
// itself when the bus returns.
func TestBusOutageKeepsSameCopyDelivery(t *testing.T) {
	m := bus.NewMemory()
	k := busKind{join: func(*testing.T) bus.Bus { return m.Join() }, settle: func() {}, mem: m}
	alice := uuid.New()
	v := fakeVerifier{"alice-jwt": alice}
	d := fakeDevices{
		"rcd_near":  {DeviceID: "dev-near", UserID: alice.String()},
		"rcd_far":   {DeviceID: "dev-far", UserID: alice.String()},
		"rcd_later": {DeviceID: "dev-later", UserID: alice.String()},
	}
	a, b := startCopy(t, k, v, d, nil), startCopy(t, k, v, d, nil)

	near, far := a.laptop("rcd_near"), b.laptop("rcd_far")
	tab, online := a.tab("alice-jwt")
	if len(online) != 2 {
		t.Fatalf("both laptops should be online, got %v", online)
	}

	m.SetDown(true)
	if name, healthy := a.hub.BusStatus(); name != "memory" || healthy {
		t.Fatalf("health must report the bus as down, got %s %v", name, healthy)
	}
	failedBefore := counterValue(busFailures.WithLabelValues("to_device"))

	// Same copy: both directions still work.
	send(t, tab, protocol.TypeSessionsList, "r1", "dev-near", nil)
	if got := recv(t, near); got.ID != "r1" {
		t.Fatalf("same-copy delivery must survive the outage, got %+v", got)
	}
	send(t, near, protocol.TypeSessionsListResult, "r1", "", protocol.SessionsListResult{})
	if got := recv(t, tab); got.Type != protocol.TypeSessionsListResult || got.ID != "r1" {
		t.Fatalf("same-copy reply must survive the outage, got %+v", got)
	}

	// Other copy: the browser is told, and the failure is counted.
	send(t, tab, protocol.TypeSessionsList, "r2", "dev-far", nil)
	wantError(t, tab, "r2", "device_offline")
	if got := counterValue(busFailures.WithLabelValues("to_device")); got != failedBefore+1 {
		t.Fatalf("the failed delivery must be counted once, counter went %v -> %v", failedBefore, got)
	}

	// A laptop that connects during the outage is served by its own copy.
	later := b.laptop("rcd_later")

	m.SetDown(false)
	// The copy that took it in announces it once the bus is back.
	wantPresence(t, tab, "dev-later", true)
	send(t, tab, protocol.TypeSessionsList, "r3", "dev-later", nil)
	if got := recv(t, later); got.ID != "r3" {
		t.Fatalf("the laptop from the outage should be reachable, got %+v", got)
	}
	send(t, tab, protocol.TypeSessionsList, "r4", "dev-far", nil)
	if got := recv(t, far); got.ID != "r4" {
		t.Fatalf("cross-copy delivery should resume, got %+v", got)
	}
}
