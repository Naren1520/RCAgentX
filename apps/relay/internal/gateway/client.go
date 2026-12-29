package gateway

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"

	"rcagentx/packages/common/protocol"
)

const (
	sendBuffer   = 256
	writeTimeout = 10 * time.Second
	pingInterval = 25 * time.Second
)

// client is one WebSocket connection. Writes go through a bounded queue so a
// stalled peer can never block the sender or grow memory without limit; a
// peer that falls behind is disconnected and reconnects.
type client struct {
	ws       *websocket.Conn
	send     chan []byte
	userID   string
	deviceID string // empty for browsers
	scope    string // browsers only: if set, the one device this connection may see

	// Devices only. connID names this connection in shared presence. seq
	// orders it against other connections of the same device on any relay
	// copy; zero means not yet claimed. seq is guarded by the hub's lock.
	connID string
	seq    uint64

	closeOnce sync.Once
	done      chan struct{}
	mu        sync.Mutex
	reason    string
}

// closeReason returns why the connection was closed, or "" if it is open.
func (c *client) closeReason() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reason
}

func newClient(ws *websocket.Conn, userID, deviceID string) *client {
	return &client{
		ws:       ws,
		send:     make(chan []byte, sendBuffer),
		userID:   userID,
		deviceID: deviceID,
		done:     make(chan struct{}),
	}
}

func (c *client) enqueue(msg []byte) error {
	select {
	case <-c.done:
		return errDeviceOffline
	default:
	}
	select {
	case c.send <- msg:
		return nil
	default:
		c.close("connection too slow")
		return errSlowConsumer
	}
}

func (c *client) sendEnvelope(env protocol.Envelope) {
	if raw, err := json.Marshal(env); err == nil {
		_ = c.enqueue(raw)
	}
}

// close ends the connection once; later calls are ignored.
func (c *client) close(reason string) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.reason = reason
		c.mu.Unlock()
		close(c.done)
	})
}

// writeLoop owns all writes to the socket and keeps it alive with pings.
func (c *client) writeLoop(ctx context.Context) {
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case msg := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.ws.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				c.close("write failed")
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				c.close("ping timed out")
				return
			}
		}
	}
}
