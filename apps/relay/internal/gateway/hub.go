// Package gateway is the WebSocket relay between browsers and laptop daemons.
//
// Isolation rule: a message only ever travels between a browser and a device
// that belong to the same account. Both ends are authenticated before they
// are registered, and every route is looked up by the account id the relay
// verified itself, never by an id supplied in a message.
package gateway

import (
	"errors"
	"sync"
)

var (
	errDeviceOffline = errors.New("device offline")
	errSlowConsumer  = errors.New("slow consumer")
)

// Hub tracks live connections for one relay process.
//
// It is in-memory, so it routes only between connections on the same node.
// To run several relay nodes, replace the two lookup maps with a message bus
// (NATS subjects "user.<id>.browsers" and "device.<id>"); nothing outside
// this file would change.
type Hub struct {
	mu       sync.RWMutex
	devices  map[string]*client              // device id -> connection
	browsers map[string]map[*client]struct{} // user id -> connections
}

func NewHub() *Hub {
	return &Hub{
		devices:  make(map[string]*client),
		browsers: make(map[string]map[*client]struct{}),
	}
}

// addDevice registers a daemon, replacing an older connection from the same
// device (for example after the laptop changed networks).
func (h *Hub) addDevice(c *client) {
	h.mu.Lock()
	old := h.devices[c.deviceID]
	h.devices[c.deviceID] = c
	h.mu.Unlock()
	if old != nil {
		old.close("replaced by a newer connection")
	}
}

// removeDevice unregisters c and reports whether it was the live connection.
func (h *Hub) removeDevice(c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.devices[c.deviceID] != c {
		return false
	}
	delete(h.devices, c.deviceID)
	return true
}

// addBrowser registers a browser unless the account is at its limit.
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
	}
	set[c] = struct{}{}
	return true
}

func (h *Hub) removeBrowser(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.browsers[c.userID]
	delete(set, c)
	if len(set) == 0 {
		delete(h.browsers, c.userID)
	}
}

// onlineDevices lists the connected devices owned by userID. A non-empty
// scope limits the answer to that one device.
func (h *Hub) onlineDevices(userID, scope string) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []string{}
	for id, c := range h.devices {
		if c.userID == userID && (scope == "" || scope == id) {
			out = append(out, id)
		}
	}
	return out
}

// toDevice delivers msg to deviceID only if userID owns it. A device owned by
// someone else is reported exactly like one that is offline.
func (h *Hub) toDevice(userID, deviceID string, msg []byte) error {
	h.mu.RLock()
	c := h.devices[deviceID]
	h.mu.RUnlock()
	if c == nil || c.userID != userID {
		return errDeviceOffline
	}
	relayed.WithLabelValues("to_device").Inc()
	return c.enqueue(msg)
}

// toBrowsers delivers a message from deviceID to every browser of userID,
// skipping connections limited to a different device.
func (h *Hub) toBrowsers(userID, deviceID string, msg []byte) {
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

// Counts returns live connection totals for health and metrics.
func (h *Hub) Counts() (devices, browsers int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, set := range h.browsers {
		browsers += len(set)
	}
	return len(h.devices), browsers
}
