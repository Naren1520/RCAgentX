package bus

import (
	"context"
	"sync"
	"time"
)

// Memory is a bus that lives inside one process. A single relay copy joins it
// alone. Tests join it several times to stand in for several copies.
type Memory struct {
	mu      sync.Mutex
	nodes   map[*memoryNode]struct{}
	owners  map[string]map[string]memoryOwner // user id -> device id -> live connection
	lastSeq uint64
	down    bool
}

type deviceKey struct{ userID, deviceID string }

type memoryOwner struct {
	seq     uint64
	connID  string
	expires time.Time
}

func NewMemory() *Memory {
	return &Memory{
		nodes:  make(map[*memoryNode]struct{}),
		owners: make(map[string]map[string]memoryOwner),
	}
}

// SetDown simulates losing the shared bus: while down, nothing is published
// and presence cannot be read or written.
func (m *Memory) SetDown(down bool) {
	m.mu.Lock()
	m.down = down
	m.mu.Unlock()
}

// Join returns one copy's view of the bus.
func (m *Memory) Join() Bus {
	n := &memoryNode{
		m:        m,
		browsers: make(map[string]struct{}),
		devices:  make(map[deviceKey]struct{}),
	}
	m.mu.Lock()
	m.nodes[n] = struct{}{}
	m.mu.Unlock()
	return n
}

// memoryNode's fields are guarded by Memory.mu.
type memoryNode struct {
	m        *Memory
	sink     Sink
	started  bool
	closed   bool
	browsers map[string]struct{}
	devices  map[deviceKey]struct{}
}

func (n *memoryNode) Name() string { return "memory" }

func (n *memoryNode) Start(ctx context.Context, sink Sink) error {
	n.m.mu.Lock()
	defer n.m.mu.Unlock()
	if n.closed {
		return ErrClosed
	}
	n.sink, n.started = sink, true
	return nil
}

func (n *memoryNode) WatchBrowsers(userID string) {
	n.m.mu.Lock()
	n.browsers[userID] = struct{}{}
	n.m.mu.Unlock()
}

func (n *memoryNode) UnwatchBrowsers(userID string) {
	n.m.mu.Lock()
	delete(n.browsers, userID)
	n.m.mu.Unlock()
}

func (n *memoryNode) WatchDevice(userID, deviceID string) {
	n.m.mu.Lock()
	n.devices[deviceKey{userID, deviceID}] = struct{}{}
	n.m.mu.Unlock()
}

func (n *memoryNode) UnwatchDevice(userID, deviceID string) {
	n.m.mu.Lock()
	delete(n.devices, deviceKey{userID, deviceID})
	n.m.mu.Unlock()
}

func (n *memoryNode) Sync(context.Context) {}

func (n *memoryNode) Publish(ctx context.Context, msg Message) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	m := n.m
	m.mu.Lock()
	if n.closed {
		m.mu.Unlock()
		return 0, ErrClosed
	}
	if m.down {
		m.mu.Unlock()
		return 0, ErrUnavailable
	}
	var targets []func(Message)
	for other := range m.nodes {
		if other == n || !other.started || other.sink.Receive == nil {
			continue
		}
		var watching bool
		if msg.Direction == ToDevice {
			_, watching = other.devices[deviceKey{msg.UserID, msg.DeviceID}]
		} else {
			_, watching = other.browsers[msg.UserID]
		}
		if watching {
			targets = append(targets, other.sink.Receive)
		}
	}
	m.mu.Unlock()

	// Outside the lock: a receiver may call back into the bus.
	for _, receive := range targets {
		receive(msg)
	}
	return len(targets), nil
}

func (n *memoryNode) Claim(ctx context.Context, c Claim, ttl time.Duration) (uint64, error) {
	m := n.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := n.usable(ctx); err != nil {
		return 0, err
	}
	now := time.Now()
	// Wall-clock based so sequences keep rising across restarts, and bumped
	// so two claims in the same instant still differ.
	seq := uint64(now.UnixMicro())
	if seq <= m.lastSeq {
		seq = m.lastSeq + 1
	}
	m.lastSeq = seq
	m.setOwner(c.UserID, c.DeviceID, memoryOwner{seq: seq, connID: c.ConnID, expires: now.Add(ttl)})
	return seq, nil
}

func (n *memoryNode) Refresh(ctx context.Context, claims []Claim, ttl time.Duration) ([]bool, error) {
	m := n.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := n.usable(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	held := make([]bool, len(claims))
	for i, c := range claims {
		cur, ok := m.owners[c.UserID][c.DeviceID]
		if ok && cur.expires.After(now) && cur.connID != c.ConnID && cur.seq > c.Seq {
			continue
		}
		m.setOwner(c.UserID, c.DeviceID, memoryOwner{seq: c.Seq, connID: c.ConnID, expires: now.Add(ttl)})
		held[i] = true
	}
	return held, nil
}

func (n *memoryNode) Release(ctx context.Context, claims []Claim) ([]bool, error) {
	m := n.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := n.usable(ctx); err != nil {
		return nil, err
	}
	held := make([]bool, len(claims))
	for i, c := range claims {
		if cur, ok := m.owners[c.UserID][c.DeviceID]; ok && cur.connID == c.ConnID && cur.seq == c.Seq {
			m.dropOwner(c.UserID, c.DeviceID)
			held[i] = true
		}
	}
	return held, nil
}

func (n *memoryNode) Online(ctx context.Context, userIDs []string) ([][]string, error) {
	m := n.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := n.usable(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([][]string, len(userIDs))
	for i, userID := range userIDs {
		for deviceID, owner := range m.owners[userID] {
			if !owner.expires.After(now) {
				m.dropOwner(userID, deviceID)
				continue
			}
			out[i] = append(out[i], deviceID)
		}
	}
	return out, nil
}

// setOwner and dropOwner must be called with Memory.mu held.
func (m *Memory) setOwner(userID, deviceID string, o memoryOwner) {
	devices := m.owners[userID]
	if devices == nil {
		devices = make(map[string]memoryOwner)
		m.owners[userID] = devices
	}
	devices[deviceID] = o
}

func (m *Memory) dropOwner(userID, deviceID string) {
	delete(m.owners[userID], deviceID)
	if len(m.owners[userID]) == 0 {
		delete(m.owners, userID)
	}
}

// usable must be called with Memory.mu held.
func (n *memoryNode) usable(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.closed {
		return ErrClosed
	}
	if n.m.down {
		return ErrUnavailable
	}
	return nil
}

func (n *memoryNode) Healthy() bool {
	n.m.mu.Lock()
	defer n.m.mu.Unlock()
	return !n.m.down && !n.closed
}

func (n *memoryNode) Close() error {
	n.m.mu.Lock()
	defer n.m.mu.Unlock()
	n.closed, n.started = true, false
	delete(n.m.nodes, n)
	return nil
}
