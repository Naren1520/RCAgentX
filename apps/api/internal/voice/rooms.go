package voice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/twitchtv/twirp"
)

// liveKitRooms closes rooms through the LiveKit server API.
type liveKitRooms struct {
	cfg    Config
	client livekit.RoomService
}

// NewRooms returns a Rooms for the configured LiveKit project. With voice
// not configured there are no rooms, and closing one does nothing.
func NewRooms(cfg Config) Rooms {
	if !cfg.Enabled() {
		return noRooms{}
	}
	// The browser is given a ws:// or wss:// address; the server API is the
	// same host over http(s).
	base := strings.Replace(strings.Replace(cfg.LiveKitURL, "wss://", "https://", 1), "ws://", "http://", 1)
	return &liveKitRooms{cfg: cfg, client: livekit.NewRoomServiceProtobufClient(base, &http.Client{Timeout: 10 * time.Second})}
}

func (l *liveKitRooms) Close(ctx context.Context, room string) error {
	token, err := auth.NewAccessToken(l.cfg.LiveKitKey, l.cfg.LiveKitSecret).
		SetValidFor(time.Minute).
		SetVideoGrant(&auth.VideoGrant{RoomCreate: true}).
		ToJWT()
	if err != nil {
		return fmt.Errorf("sign room request: %w", err)
	}
	ctx, err = twirp.WithHTTPRequestHeaders(ctx, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		return fmt.Errorf("prepare room request: %w", err)
	}
	_, err = l.client.DeleteRoom(ctx, &livekit.DeleteRoomRequest{Room: room})
	var terr twirp.Error
	if errors.As(err, &terr) && terr.Code() == twirp.NotFound {
		return nil // already gone, which is what was wanted
	}
	if err != nil {
		return fmt.Errorf("close room: %w", err)
	}
	return nil
}

type noRooms struct{}

func (noRooms) Close(context.Context, string) error { return nil }
