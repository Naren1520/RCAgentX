// Package voice starts voice calls. It hands the browser a LiveKit room token
// and tells LiveKit to send the voice agent into that room with a grant that
// lets the agent reach one laptop of the calling user.
package voice

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/observe"
	"rcagentx/packages/common/voicegrant"
)

// AgentName must match the name the voice worker registers with.
const AgentName = "rcagentx-voice"

var callsStarted = observe.Counter("rcagentx_voice_calls_started_total", "Voice calls started.")

// maxCall bounds how long one call's credentials stay valid.
const maxCall = time.Hour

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

// Session is what the browser needs to join the call.
type Session struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Room  string `json:"room"`
}

// dispatch is the metadata the voice agent receives with its job.
type dispatch struct {
	Grant      string `json:"grant"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
}

type Service struct {
	cfg     Config
	signer  *voicegrant.Signer // nil when voice is not configured
	devices Devices
}

func NewService(cfg Config, signer *voicegrant.Signer, devices Devices) *Service {
	return &Service{cfg: cfg, signer: signer, devices: devices}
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
	grant, err := s.signer.Sign(userID, deviceID, maxCall)
	if err != nil {
		return Session{}, apperr.Internal(err)
	}
	meta, err := json.Marshal(dispatch{Grant: grant, DeviceID: deviceID, DeviceName: name})
	if err != nil {
		return Session{}, apperr.Internal(err)
	}

	// A fresh, unguessable room per call: nobody else can be given a token
	// for it, and it disappears when the call ends.
	room := "call-" + uuid.NewString()
	token, err := auth.NewAccessToken(s.cfg.LiveKitKey, s.cfg.LiveKitSecret).
		SetIdentity("user-" + userID).
		SetValidFor(maxCall).
		SetVideoGrant(&auth.VideoGrant{RoomJoin: true, Room: room}).
		SetRoomConfig(&livekit.RoomConfiguration{
			Agents: []*livekit.RoomAgentDispatch{{AgentName: AgentName, Metadata: string(meta)}},
		}).
		ToJWT()
	if err != nil {
		return Session{}, apperr.Internal(err)
	}
	callsStarted.WithLabelValues().Inc()
	return Session{URL: s.cfg.LiveKitURL, Token: token, Room: room}, nil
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
