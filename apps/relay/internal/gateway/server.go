package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/time/rate"

	"rcagentx/apps/relay/internal/deviceauth"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/protocol"
)

const (
	authTimeout        = 10 * time.Second
	maxBrowsersPerUser = 10
	revalidateInterval = 30 * time.Second

	// Close codes in the application range (4000-4999).
	closeUnauthorized = websocket.StatusCode(4001)
	closeRevoked      = websocket.StatusCode(4003)
	closeTooMany      = websocket.StatusCode(4008)
)

// TokenVerifier checks a browser's access token.
type TokenVerifier interface {
	Verify(token string) (authn.User, error)
}

// DeviceAuth checks a daemon's device token.
type DeviceAuth interface {
	Authenticate(ctx context.Context, token string) (deviceauth.Identity, error)
	Touch(ctx context.Context, deviceID string) (bool, error)
}

type Server struct {
	hub             *Hub
	verifier        TokenVerifier
	devices         DeviceAuth
	originHosts     []string
	revalidateEvery time.Duration
}

// NewServer builds the gateway. allowedOrigins are full origins such as
// "https://app.example.com"; browsers from any other origin are refused.
func NewServer(hub *Hub, verifier TokenVerifier, devices DeviceAuth, allowedOrigins []string) *Server {
	s := &Server{hub: hub, verifier: verifier, devices: devices, revalidateEvery: revalidateInterval}
	for _, o := range allowedOrigins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			s.originHosts = append(s.originHosts, u.Host)
		}
	}
	return s
}

// HandleBrowser serves a browser connection. Browsers cannot set headers on a
// WebSocket, so the access token arrives as the first message rather than in
// the URL, where it would end up in logs and history.
func (s *Server) HandleBrowser(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.originHosts})
	if err != nil {
		return // Accept already wrote the HTTP error.
	}
	defer ws.CloseNow()
	ws.SetReadLimit(protocol.MaxMessageBytes)
	ctx := r.Context()

	authCtx, cancel := context.WithTimeout(ctx, authTimeout)
	env, err := readEnvelope(authCtx, ws)
	cancel()
	if err != nil || env.Type != protocol.TypeAuth {
		_ = ws.Close(closeUnauthorized, "authenticate first")
		return
	}
	user, err := s.verifyAuth(env)
	if err != nil {
		_ = ws.Close(closeUnauthorized, "invalid session")
		return
	}

	c := newClient(ws, user.ID.String(), "")
	c.scope = user.DeviceScope
	if !s.hub.addBrowser(c, maxBrowsersPerUser) {
		_ = ws.Close(closeTooMany, "too many open tabs")
		return
	}
	defer s.hub.removeBrowser(c)

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go c.writeLoop(ctx)
	go func() { // unblock the read loop when the client is closed elsewhere
		select {
		case <-c.done:
			stop()
		case <-ctx.Done():
		}
	}()

	ok, _ := protocol.New(protocol.TypeAuthOK, env.ID, "", protocol.AuthOKPayload{Online: s.hub.onlineDevices(ctx, c.userID, c.scope)})
	c.sendEnvelope(ok)

	// The connection may not outlive the access token. The browser sends a
	// fresh "auth" message whenever its session is refreshed.
	expiry := time.NewTimer(time.Until(user.ExpiresAt))
	defer expiry.Stop()
	go func() {
		select {
		case <-expiry.C:
			c.close("session expired")
		case <-ctx.Done():
		}
	}()

	limiter := rate.NewLimiter(20, 40)
	for {
		env, err := readEnvelope(ctx, ws)
		if err != nil {
			s.finish(ws, c, err)
			return
		}
		if !limiter.Allow() {
			c.sendEnvelope(protocol.NewError(env.ID, env.DeviceID, "rate_limited", "Slow down a little."))
			continue
		}

		switch {
		case env.Type == protocol.TypeAuth:
			fresh, err := s.verifyAuth(env)
			if err != nil || fresh.ID != user.ID || fresh.DeviceScope != user.DeviceScope {
				c.close("invalid session")
				continue
			}
			expiry.Reset(time.Until(fresh.ExpiresAt))

		case protocol.BrowserToDevice[env.Type]:
			if env.DeviceID == "" {
				c.sendEnvelope(protocol.NewError(env.ID, "", "invalid_request", "Choose a laptop first."))
				continue
			}
			if user.DeviceScope != "" && protocol.PersonOnly[env.Type] {
				c.sendEnvelope(protocol.NewError(env.ID, env.DeviceID, "forbidden", "Only the account's owner can answer that, on the website."))
				continue
			}
			if user.DeviceScope != "" && env.DeviceID != user.DeviceScope {
				c.sendEnvelope(protocol.NewError(env.ID, env.DeviceID, "forbidden", "This call can only reach the laptop it was started for."))
				continue
			}
			raw, _ := json.Marshal(env)
			if err := s.hub.toDevice(ctx, c.userID, env.DeviceID, raw); err != nil {
				c.sendEnvelope(protocol.NewError(env.ID, env.DeviceID, "device_offline",
					"That laptop is offline. Check that it is awake and the daemon is running."))
			}

		default:
			c.sendEnvelope(protocol.NewError(env.ID, env.DeviceID, "unknown_type", "Unsupported message."))
		}
	}
}

// HandleDevice serves a daemon connection, authenticated by its device token
// in the Authorization header before the upgrade.
func (s *Server) HandleDevice(w http.ResponseWriter, r *http.Request) {
	token, ok := authn.BearerToken(r)
	if !ok {
		httpx.Error(w, r, apperr.Unauthorized("Device token is required."))
		return
	}
	id, err := s.devices.Authenticate(r.Context(), token)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(protocol.MaxMessageBytes)

	ctx, stop := context.WithCancel(r.Context())
	defer stop()

	c := newClient(ws, id.UserID, id.DeviceID)
	s.hub.addDevice(ctx, c)
	s.hub.announce(c, true)
	slog.Info("device connected", "device_id", c.deviceID)
	defer func() {
		if s.hub.removeDevice(c) {
			s.hub.announce(c, false)
		}
		slog.Info("device disconnected", "device_id", c.deviceID, "reason", c.closeReason())
	}()

	go c.writeLoop(ctx)
	go func() {
		select {
		case <-c.done:
			stop()
		case <-ctx.Done():
		}
	}()
	go s.revalidate(ctx, c)

	hello, _ := protocol.New(protocol.TypeHello, "", c.deviceID, nil)
	c.sendEnvelope(hello)

	limiter := rate.NewLimiter(200, 400)
	for {
		env, err := readEnvelope(ctx, ws)
		if err != nil {
			s.finish(ws, c, err)
			return
		}
		if !protocol.DeviceToBrowser[env.Type] {
			continue
		}
		if err := limiter.Wait(ctx); err != nil {
			return
		}
		// Stamp the sender ourselves so a daemon cannot speak for another device.
		env.DeviceID = c.deviceID
		raw, _ := json.Marshal(env)
		s.hub.toBrowsers(c.userID, c.deviceID, raw)
	}
}

// revalidate drops the connection soon after the device is revoked. It runs
// on the relay copy that holds the connection, so it needs no coordination.
func (s *Server) revalidate(ctx context.Context, c *client) {
	t := time.NewTicker(s.revalidateEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			active, err := s.devices.Touch(ctx, c.deviceID)
			if err != nil {
				slog.Warn("device revalidation failed", "device_id", c.deviceID, "err", err)
				continue // a database blip must not disconnect every laptop
			}
			if !active {
				c.close("revoked")
				return
			}
		}
	}
}

func (s *Server) verifyAuth(env protocol.Envelope) (authn.User, error) {
	var p protocol.AuthPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.Token == "" {
		return authn.User{}, errors.New("missing token")
	}
	return s.verifier.Verify(p.Token)
}

// finish sends the right close frame for how the connection ended.
func (s *Server) finish(ws *websocket.Conn, c *client, readErr error) {
	reason := c.closeReason()
	switch reason {
	case "revoked":
		_ = ws.Close(closeRevoked, "device access removed")
	case "session expired", "invalid session":
		_ = ws.Close(closeUnauthorized, reason)
	case "":
		c.close("peer closed")
		if websocket.CloseStatus(readErr) == -1 && !errors.Is(readErr, context.Canceled) {
			_ = ws.Close(websocket.StatusPolicyViolation, "invalid message")
		}
	default:
		_ = ws.Close(websocket.StatusGoingAway, reason)
	}
}

func readEnvelope(ctx context.Context, ws *websocket.Conn) (protocol.Envelope, error) {
	var env protocol.Envelope
	typ, data, err := ws.Read(ctx)
	if err != nil {
		return env, err
	}
	if typ != websocket.MessageText {
		return env, errors.New("binary frames are not supported")
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return env, err
	}
	if env.V != protocol.Version || env.Type == "" {
		return env, errors.New("unsupported protocol version")
	}
	return env, nil
}
