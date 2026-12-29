// Package gateway is the WebSocket relay between browsers and laptop daemons.
//
// Isolation rule: a message only ever travels between a browser and a device
// that belong to the same account. Both ends are authenticated before they
// are registered, and every route is looked up by the account id the relay
// verified itself, never by an id supplied in a message.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"rcagentx/apps/relay/internal/bus"
	"rcagentx/packages/common/protocol"
)

var (
	errDeviceOffline = errors.New("device offline")
	errSlowConsumer  = errors.New("slow consumer")
)

const (
	// A laptop's shared "online" record lasts presenceTTL and is renewed
	// every presenceBeat, so a relay copy that dies takes its laptops
	// offline within presenceTTL.
	presenceTTL  = 45 * time.Second
	presenceBeat = 15 * time.Second

	busTimeout      = 2 * time.Second
	shutdownTimeout = 3 * time.Second
	busWarnEvery    = 10 * time.Second

	reasonReplaced = "replaced by a newer connection"
)

// Hub tracks the live connections of this relay copy and routes between them.
//
// Connections on the same copy are always reached directly. Everything for a
// connection on another copy goes through the bus, on a channel named after
// the account and device ids this copy verified. A message arriving from the
// bus is checked against the receiving connection's own account again, so the
// isolation rule holds on both sides.
type Hub struct {
	bus  bus.Bus
	ttl  time.Duration
	beat time.Duration

	mu       sync.RWMutex
	devices  map[string]*client              // device id -> connection
	byUser   map[string]map[string]struct{}  // user id -> ids of its devices connected here
	browsers map[string]map[*client]struct{} // user id -> connections
	presence map[string]*userPresence        // accounts with a browser here

	lastBusWarn atomic.Int64
}

// userPresence is what the browsers of one account on this copy have been
// told about which of its laptops are online.
type userPresence struct {
	online map[string]struct{}
	filled bool // seeded from the shared list when the first browser connected
	// doubt holds differences between online and the shared list that were
	// seen once (device id -> online in the shared list). A difference is
	// acted on only if the next heartbeat still sees it: usually it is just
	// a presence message that has not arrived yet.
	doubt map[string]bool
}

// NewHub returns a hub for a relay that runs as a single copy.
func NewHub() *Hub { return NewSharedHub(bus.NewMemory().Join()) }

// NewSharedHub returns a hub that reaches other relay copies through b.
// Call Start, then Run, to exchange messages and presence with them.
func NewSharedHub(b bus.Bus) *Hub {
	return &Hub{
		bus:      b,
		ttl:      presenceTTL,
		beat:     presenceBeat,
		devices:  make(map[string]*client),
		byUser:   make(map[string]map[string]struct{}),
		browsers: make(map[string]map[*client]struct{}),
		presence: make(map[string]*userPresence),
	}
}

// Start begins receiving from the other copies. An unreachable bus is not an
// error: the hub serves its own connections and joins the others when it can.
func (h *Hub) Start(ctx context.Context) error {
	if err := h.bus.Start(ctx, bus.Sink{Receive: h.receive, Dropped: h.dropped}); err != nil {
		return fmt.Errorf("start relay bus: %w", err)
	}
	return nil
}

// Run keeps shared presence fresh until ctx ends, then marks this copy's
// laptops offline for the others.
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(h.beat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			h.releaseAll()
			return
		case <-t.C:
			h.heartbeat(ctx)
		}
	}
}

// BusStatus names the bus in use and reports whether other copies are reachable.
func (h *Hub) BusStatus() (name string, healthy bool) {
	return h.bus.Name(), h.bus.Healthy()
}

// --- devices --------------------------------------------------------------

// addDevice registers a daemon as the live connection for its device. An
// older connection is closed, whether it is on this copy (for example after
// the laptop changed networks) or on another one.
func (h *Hub) addDevice(ctx context.Context, c *client) {
	c.connID = uuid.NewString()
	ctx, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()

	// Claimed before it is registered, so a takeover notice from an older
	// connection elsewhere can never close this newer one.
	seq, err := h.bus.Claim(ctx, bus.Claim{UserID: c.userID, DeviceID: c.deviceID, ConnID: c.connID}, h.ttl)
	if err != nil {
		h.busFailed("presence", 1, err) // the heartbeat claims it once the bus is back
	}

	h.mu.Lock()
	c.seq = seq
	old := h.devices[c.deviceID]
	if old != nil {
		h.forgetDevice(old)
	}
	h.devices[c.deviceID] = c
	set := h.byUser[c.userID]
	if set == nil {
		set = make(map[string]struct{})
		h.byUser[c.userID] = set
	}
	set[c.deviceID] = struct{}{}
	h.bus.WatchDevice(c.userID, c.deviceID)
	h.mu.Unlock()

	if old != nil {
		old.close(reasonReplaced)
	}
	// Listening before anyone is told the laptop is here.
	h.bus.Sync(ctx)
	if seq != 0 {
		h.publishTakeover(ctx, c, seq)
	}
}

// forgetDevice drops c from the maps. The caller holds h.mu and has checked
// that c is the registered connection.
func (h *Hub) forgetDevice(c *client) {
	delete(h.devices, c.deviceID)
	delete(h.byUser[c.userID], c.deviceID)
	if len(h.byUser[c.userID]) == 0 {
		delete(h.byUser, c.userID)
	}
	h.bus.UnwatchDevice(c.userID, c.deviceID)
}

func (h *Hub) publishTakeover(ctx context.Context, c *client, seq uint64) {
	_, err := h.bus.Publish(ctx, bus.Message{
		Kind: bus.Takeover, Direction: bus.ToDevice, UserID: c.userID, DeviceID: c.deviceID, Seq: seq,
	})
	if err != nil {
		// A copy that misses this learns it from its next heartbeat.
		h.busFailed("takeover", 1, err)
	}
}

// removeDevice unregisters c and reports whether the device is now offline:
// false when a newer connection, here or on another copy, has replaced c.
func (h *Hub) removeDevice(c *client) bool {
	h.mu.Lock()
	if h.devices[c.deviceID] != c {
		h.mu.Unlock()
		return false
	}
	h.forgetDevice(c)
	seq := c.seq
	h.mu.Unlock()
	if seq == 0 {
		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
	defer cancel()
	held, err := h.bus.Release(ctx, []bus.Claim{{UserID: c.userID, DeviceID: c.deviceID, ConnID: c.connID, Seq: seq}})
	if err != nil {
		h.busFailed("presence", 1, err)
		return true
	}
	return held[0]
}

// evict closes c because a newer connection for its device exists elsewhere.
func (h *Hub) evict(c *client) {
	h.mu.Lock()
	if h.devices[c.deviceID] == c {
		h.forgetDevice(c)
	}
	h.mu.Unlock()
	c.close(reasonReplaced)
}

// --- browsers -------------------------------------------------------------

// addBrowser registers a browser unless the account is at its limit on this
// copy.
func (h *Hub) addBrowser(c *client, maxPerUser int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.browsers[c.userID]
	if len(set) >= maxPerUser {
		return false
	}
	if set == nil {
		set = make(map[*client]struct{})
		h.browsers[c.userID] = set
		h.presence[c.userID] = &userPresence{online: make(map[string]struct{})}
		h.bus.WatchBrowsers(c.userID)
	}
	set[c] = struct{}{}
	return true
}

func (h *Hub) removeBrowser(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.browsers[c.userID]
	if _, ok := set[c]; !ok {
		return
	}
	delete(set, c)
	if len(set) == 0 {
		delete(h.browsers, c.userID)
		delete(h.presence, c.userID)
		h.bus.UnwatchBrowsers(c.userID)
	}
}

// onlineDevices lists the devices owned by userID that are connected to any
// copy. A non-empty scope limits the answer to that one device. If the bus
// cannot be asked, the answer is this copy's laptops plus whatever presence
// messages have reported.
func (h *Hub) onlineDevices(ctx context.Context, userID, scope string) []string {
	ctx, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	// The browser must be listening before it is told who it can talk to.
	h.bus.Sync(ctx)
	var shared []string
	lists, err := h.bus.Online(ctx, []string{userID})
	if err != nil {
		h.busFailed("presence", 1, err)
	} else {
		shared = lists[0]
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.presence[userID]
	if err == nil && p != nil && !p.filled {
		// First read for this account: nobody has been told anything yet.
		for _, id := range shared {
			p.online[id] = struct{}{}
		}
		for id := range h.byUser[userID] {
			p.online[id] = struct{}{}
		}
		p.filled, p.doubt = true, nil
	}
	if err != nil && p != nil {
		// Without the shared list, fall back on what presence messages said.
		for id := range p.online {
			shared = append(shared, id)
		}
	}

	out := []string{}
	for id := range h.byUser[userID] {
		if scope == "" || scope == id {
			out = append(out, id)
		}
	}
	for _, id := range shared {
		if _, local := h.byUser[userID][id]; !local && (scope == "" || scope == id) {
			out = append(out, id)
		}
	}
	return out
}

// reconcile brings what this copy's browsers of userID believe in line with
// the shared list, and tells them about any lasting difference. This repairs
// presence after missed messages and after another copy died.
func (h *Hub) reconcile(userID string, shared []string) {
	h.mu.Lock()
	p := h.presence[userID]
	if p == nil {
		h.mu.Unlock()
		return
	}
	actual := make(map[string]struct{}, len(shared)+len(h.byUser[userID]))
	for _, id := range shared {
		actual[id] = struct{}{}
	}
	for id := range h.byUser[userID] {
		actual[id] = struct{}{}
	}
	doubt := make(map[string]bool)
	var cameOnline, wentOffline []string
	for id := range actual {
		if _, known := p.online[id]; known {
			continue
		}
		if seenOnline, twice := p.doubt[id]; twice && seenOnline {
			p.online[id] = struct{}{}
			cameOnline = append(cameOnline, id)
		} else {
			doubt[id] = true
		}
	}
	for id := range p.online {
		if _, still := actual[id]; still {
			continue
		}
		if seenOnline, twice := p.doubt[id]; twice && !seenOnline {
			delete(p.online, id)
			wentOffline = append(wentOffline, id)
		} else {
			doubt[id] = false
		}
	}
	p.doubt = doubt
	h.mu.Unlock()

	for _, id := range cameOnline {
		h.localBrowsers(userID, id, presenceEnvelope(id, true))
	}
	for _, id := range wentOffline {
		h.localBrowsers(userID, id, presenceEnvelope(id, false))
	}
}

func presenceEnvelope(deviceID string, online bool) []byte {
	env, _ := protocol.New(protocol.TypePresence, "", deviceID, protocol.PresencePayload{Online: online})
	raw, _ := json.Marshal(env)
	return raw
}

// notePresence records a presence change the account's browsers are about to
// be told.
func (h *Hub) notePresence(userID, deviceID string, online bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.presence[userID]
	if p == nil {
		return
	}
	if online {
		p.online[deviceID] = struct{}{}
	} else {
		delete(p.online, deviceID)
	}
	delete(p.doubt, deviceID)
}

// --- routing --------------------------------------------------------------

// toDevice delivers msg to deviceID only if userID owns it. A device owned by
// someone else is reported exactly like one that is offline.
func (h *Hub) toDevice(ctx context.Context, userID, deviceID string, msg []byte) error {
	h.mu.RLock()
	c := h.devices[deviceID]
	h.mu.RUnlock()
	if c != nil {
		if c.userID != userID {
			return errDeviceOffline
		}
		relayed.WithLabelValues("to_device").Inc()
		return c.enqueue(msg)
	}

	// Not here. The channel is named after the sender's own account, so this
	// can only ever reach a laptop of that account.
	ctx, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	listeners, err := h.bus.Publish(ctx, bus.Message{
		Kind: bus.Envelope, Direction: bus.ToDevice, UserID: userID, DeviceID: deviceID, Data: msg,
	})
	if err != nil {
		h.busFailed("to_device", 1, err)
		return errDeviceOffline
	}
	if listeners == 0 {
		return errDeviceOffline
	}
	return nil
}

// toBrowsers delivers a message from deviceID to every browser of userID on
// any copy, skipping connections limited to a different device.
func (h *Hub) toBrowsers(userID, deviceID string, msg []byte) {
	h.localBrowsers(userID, deviceID, msg)
	h.publishToBrowsers(bus.Message{Kind: bus.Envelope, UserID: userID, DeviceID: deviceID, Data: msg})
}

// announce tells the account's browsers that c's device went online or offline.
func (h *Hub) announce(c *client, online bool) {
	msg := presenceEnvelope(c.deviceID, online)
	h.notePresence(c.userID, c.deviceID, online)
	h.localBrowsers(c.userID, c.deviceID, msg)
	h.publishToBrowsers(bus.Message{Kind: bus.Presence, UserID: c.userID, DeviceID: c.deviceID, Online: online, Data: msg})
}

func (h *Hub) publishToBrowsers(m bus.Message) {
	m.Direction = bus.ToBrowsers
	if _, err := h.bus.Publish(context.Background(), m); err != nil {
		h.busFailed("to_browser", 1, err)
	}
}

func (h *Hub) localBrowsers(userID, deviceID string, msg []byte) {
	h.mu.RLock()
	targets := make([]*client, 0, len(h.browsers[userID]))
	for c := range h.browsers[userID] {
		if c.scope == "" || c.scope == deviceID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		relayed.WithLabelValues("to_browser").Inc()
		_ = c.enqueue(msg)
	}
}

// receive handles a message another copy published. The bus fills UserID
// from the channel this copy subscribed to, and it is matched against the
// local connection again here.
func (h *Hub) receive(m bus.Message) {
	switch {
	case m.Kind == bus.Takeover:
		h.mu.Lock()
		c := h.devices[m.DeviceID]
		if c == nil || c.userID != m.UserID || c.seq >= m.Seq {
			h.mu.Unlock()
			return
		}
		h.forgetDevice(c)
		h.mu.Unlock()
		c.close(reasonReplaced)

	case m.Kind == bus.Presence:
		h.notePresence(m.UserID, m.DeviceID, m.Online)
		h.localBrowsers(m.UserID, m.DeviceID, m.Data)

	case m.Kind == bus.Envelope && m.Direction == bus.ToDevice:
		h.mu.RLock()
		c := h.devices[m.DeviceID]
		h.mu.RUnlock()
		if c == nil || c.userID != m.UserID {
			return
		}
		relayed.WithLabelValues("to_device").Inc()
		_ = c.enqueue(m.Data)

	case m.Kind == bus.Envelope && m.Direction == bus.ToBrowsers:
		h.localBrowsers(m.UserID, m.DeviceID, m.Data)
	}
}

// --- upkeep ---------------------------------------------------------------

// heartbeat renews this copy's laptops in the shared presence list, closes
// any that a newer connection elsewhere has replaced, and corrects what local
// browsers believe about laptops on other copies.
func (h *Hub) heartbeat(ctx context.Context) {
	if !h.bus.Healthy() {
		return
	}
	h.mu.RLock()
	var unclaimed, claimed []*client
	var claims []bus.Claim
	for _, c := range h.devices {
		if c.seq == 0 {
			unclaimed = append(unclaimed, c)
			continue
		}
		claimed = append(claimed, c)
		claims = append(claims, bus.Claim{UserID: c.userID, DeviceID: c.deviceID, ConnID: c.connID, Seq: c.seq})
	}
	users := make([]string, 0, len(h.presence))
	for id := range h.presence {
		users = append(users, id)
	}
	h.mu.RUnlock()

	// Laptops that connected while the bus was away.
	for _, c := range unclaimed {
		if ctx.Err() != nil {
			return
		}
		h.claimLate(ctx, c)
	}

	if len(claims) > 0 {
		held, err := h.bus.Refresh(ctx, claims, h.ttl)
		if err != nil {
			h.busFailed("presence", len(claims), err)
		} else {
			for i, ok := range held {
				if !ok {
					h.evict(claimed[i])
				}
			}
		}
	}

	if len(users) > 0 {
		lists, err := h.bus.Online(ctx, users)
		if err != nil {
			h.busFailed("presence", 1, err)
			return
		}
		for i, userID := range users {
			h.reconcile(userID, lists[i])
		}
	}
}

func (h *Hub) claimLate(ctx context.Context, c *client) {
	ctx, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	claim := bus.Claim{UserID: c.userID, DeviceID: c.deviceID, ConnID: c.connID}
	seq, err := h.bus.Claim(ctx, claim, h.ttl)
	if err != nil {
		h.busFailed("presence", 1, err)
		return
	}
	h.mu.Lock()
	current := h.devices[c.deviceID] == c
	if current {
		c.seq = seq
	}
	h.mu.Unlock()
	if !current {
		claim.Seq = seq
		if _, err := h.bus.Release(ctx, []bus.Claim{claim}); err != nil {
			h.busFailed("presence", 1, err)
		}
		return
	}
	h.publishTakeover(ctx, c, seq)
	h.publishToBrowsers(bus.Message{
		Kind: bus.Presence, UserID: c.userID, DeviceID: c.deviceID, Online: true, Data: presenceEnvelope(c.deviceID, true),
	})
}

// releaseAll gives up every claim at shutdown so other copies stop listing
// this copy's laptops without waiting for the records to expire.
func (h *Hub) releaseAll() {
	h.mu.RLock()
	claims := make([]bus.Claim, 0, len(h.devices))
	for _, c := range h.devices {
		if c.seq != 0 {
			claims = append(claims, bus.Claim{UserID: c.userID, DeviceID: c.deviceID, ConnID: c.connID, Seq: c.seq})
		}
	}
	h.mu.RUnlock()
	if len(claims) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if _, err := h.bus.Release(ctx, claims); err != nil {
		slog.Warn("could not mark laptops offline on the relay bus; they expire by themselves", "err", err)
	}
}

func (h *Hub) dropped(_ bus.Direction, count int, err error) {
	h.busFailed("to_browser", count, err)
}

// busFailed counts something that could not reach the other copies. It logs
// at most every busWarnEvery so an outage cannot flood the log.
func (h *Hub) busFailed(op string, count int, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	busFailures.WithLabelValues(op).Add(float64(count))
	now := time.Now().UnixNano()
	last := h.lastBusWarn.Load()
	if now-last < int64(busWarnEvery) || !h.lastBusWarn.CompareAndSwap(last, now) {
		return
	}
	slog.Warn("could not reach other relay copies; connections on this copy are not affected", "op", op, "err", err)
}

// Counts returns live connection totals for health and metrics.
func (h *Hub) Counts() (devices, browsers int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, set := range h.browsers {
		browsers += len(set)
	}
	return len(h.devices), browsers
}
