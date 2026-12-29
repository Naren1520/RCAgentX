// Package voice starts voice calls. It hands the browser a LiveKit room token
// and tells LiveKit to send the voice agent into that room with a grant that
// lets the agent reach one laptop of the calling user.
package voice

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"

	"rcagentx/apps/api/internal/billing"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/observe"
	"rcagentx/packages/common/voicegrant"
)

// AgentName must match the name the voice worker registers with.
const AgentName = "rcagentx-voice"

var callsStarted = observe.Counter("rcagentx_voice_calls_started_total", "Voice calls started.")

// joinWindow is how long the browser has to join after asking for a call.
const joinWindow = 2 * time.Minute

var roomName = regexp.MustCompile(`^call-[0-9a-f-]{36}$`)

// Config is the LiveKit project the API issues tokens for.
type Config struct {
	LiveKitURL    string
	LiveKitKey    string
	LiveKitSecret string
}

// Enabled reports whether voice is configured at all.
func (c Config) Enabled() bool {
	return c.LiveKitURL != "" && c.LiveKitKey != "" && c.LiveKitSecret != ""
}

// Devices is the part of the devices feature that voice depends on.
type Devices interface {
	// NameFor returns the device's name if it belongs to userID and is active.
	NameFor(ctx context.Context, userID, deviceID string) (string, error)
}

// Meter is the part of billing that voice depends on: it decides whether a
// call may start and for how long, and keeps the record time is counted from.
type Meter interface {
	StartCall(ctx context.Context, userID, deviceID, room string) (billing.Call, error)
	CancelCall(ctx context.Context, room string)
	OwnsOpenCall(ctx context.Context, userID, room string) (bool, error)
	EndCall(ctx context.Context, room string) error
}

// Rooms closes a call on the voice server, which disconnects everyone in it.
type Rooms interface {
	Close(ctx context.Context, room string) error
}

// Session is what the browser needs to join the call.
type Session struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Room  string `json:"room"`
	// MaxSeconds is how long this call may last under the person's plan.
	MaxSeconds int `json:"max_seconds"`
}

// dispatch is the metadata the voice agent receives with its job.
type dispatch struct {
	Grant      string `json:"grant"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	// MaxSeconds tells the agent when to end the call.
	MaxSeconds int `json:"max_seconds"`
}

type Service struct {
	cfg     Config
	signer  *voicegrant.Signer // nil when voice is not configured
	devices Devices
	meter   Meter
	rooms   Rooms
}

func NewService(cfg Config, signer *voicegrant.Signer, devices Devices, meter Meter, rooms Rooms) *Service {
	return &Service{cfg: cfg, signer: signer, devices: devices, meter: meter, rooms: rooms}
}

// Start creates a one-off room for the user and the agent.
func (s *Service) Start(ctx context.Context, userID, deviceID string) (Session, error) {
	if !s.cfg.Enabled() || s.signer == nil {
		return Session{}, apperr.New(http.StatusServiceUnavailable, "voice_unavailable", "Voice calls are not set up on this server yet.")
	}
	name, err := s.devices.NameFor(ctx, userID, deviceID)
	if err != nil {
		return Session{}, err
	}

	// A fresh, unguessable room per call: nobody else can be given a token
	// for it, and it disappears when the call ends.
	room := "call-" + uuid.NewString()

	// The plan decides whether the call may start and how long it may last.
	call, err := s.meter.StartCall(ctx, userID, deviceID, room)
	if err != nil {
		return Session{}, err
	}
	// One call at a time: an earlier one that was still open ends now.
	for _, old := range call.Replaced {
		if err := s.rooms.Close(ctx, old); err != nil {
			slog.Warn("could not close an earlier call", "room", old, "err", err)
		}
	}
	session, err := s.issue(userID, deviceID, name, room, call.MaxSeconds)
	if err != nil {
		s.meter.CancelCall(ctx, room) // nothing was handed out, so nothing is counted
		return Session{}, err
	}
	callsStarted.WithLabelValues().Inc()
	return session, nil
}

func (s *Service) issue(userID, deviceID, name, room string, maxSeconds int) (Session, error) {
	length := time.Duration(maxSeconds) * time.Second
	// The agent's access to the laptop lasts exactly as long as the call may.
	grant, err := s.signer.Sign(userID, deviceID, length+joinWindow)
	if err != nil {
		return Session{}, apperr.Internal(err)
	}
	meta, err := json.Marshal(dispatch{Grant: grant, DeviceID: deviceID, DeviceName: name, MaxSeconds: maxSeconds})
	if err != nil {
		return Session{}, apperr.Internal(err)
	}
	token, err := auth.NewAccessToken(s.cfg.LiveKitKey, s.cfg.LiveKitSecret).
		SetIdentity("user-" + userID).
		SetValidFor(joinWindow).
		SetVideoGrant(&auth.VideoGrant{RoomJoin: true, Room: room}).
		SetRoomConfig(&livekit.RoomConfiguration{
			Agents: []*livekit.RoomAgentDispatch{{AgentName: AgentName, Metadata: string(meta)}},
		}).
		ToJWT()
	if err != nil {
		return Session{}, apperr.Internal(err)
	}
	return Session{URL: s.cfg.LiveKitURL, Token: token, Room: room, MaxSeconds: maxSeconds}, nil
}

// End hangs up the person's call and stops counting its time. The call is
// closed on the voice server first, so reporting the end really ends it: the
// time can only stop counting once nobody can still be talking.
func (s *Service) End(ctx context.Context, userID, room string) error {
	if !roomName.MatchString(room) {
		return apperr.Invalid("That is not a call.")
	}
	mine, err := s.meter.OwnsOpenCall(ctx, userID, room)
	if err != nil {
		return err
	}
	if !mine {
		return nil // already ended, or not this person's: nothing to do, and nothing to reveal
	}
	if err := s.rooms.Close(ctx, room); err != nil {
		return apperr.New(http.StatusBadGateway, "voice_unavailable", "The call could not be ended cleanly. It ends by itself shortly.").Wrap(err)
	}
	return s.meter.EndCall(ctx, room)
}

// Finished is called when the voice server reports that a room has closed.
func (s *Service) Finished(ctx context.Context, room string) error {
	if !roomName.MatchString(room) {
		return nil
	}
	return s.meter.EndCall(ctx, room)
}

type Handler struct {
	svc     *Service
	limiter *httpx.Limiter // per user: starting calls costs money
}

func NewHandler(svc *Service, limiter *httpx.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/voice/session", httpx.Wrap(h.start))
	r.Post("/voice/session/end", httpx.Wrap(h.end))
}

// WebhookRoutes receive events from the voice server. They carry no user
// sign-in: each request is signed with the LiveKit API secret instead.
func (h *Handler) WebhookRoutes(r chi.Router) {
	r.Post("/voice/webhook", httpx.Wrap(h.webhook))
}

func (h *Handler) end(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	var body struct {
		Room string `json:"room"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := h.svc.End(r.Context(), user.ID.String(), body.Room); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) error {
	if !h.svc.cfg.Enabled() {
		return apperr.NotFound("No such endpoint.")
	}
	event, err := readWebhook(r, h.svc.cfg.LiveKitKey, h.svc.cfg.LiveKitSecret)
	if err != nil {
		return apperr.Unauthorized("The event's signature is not valid.")
	}
	if event.Event == "room_finished" {
		if err := h.svc.Finished(r.Context(), event.Room.Name); err != nil {
			return err // the voice server retries
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.limiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	id, err := uuid.Parse(body.DeviceID)
	if err != nil {
		return apperr.Invalid("Choose a laptop to call.")
	}
	session, err := h.svc.Start(r.Context(), user.ID.String(), id.String())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, session)
	return nil
}
