package gateway

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/voicegrant"
)

// GrantVerifier accepts either a Supabase access token (a person's browser)
// or a voice grant (the voice agent acting for that person on one laptop).
type GrantVerifier struct {
	Users  TokenVerifier
	Grants *voicegrant.Signer // nil disables voice grants
}

func (v GrantVerifier) Verify(token string) (authn.User, error) {
	if !strings.HasPrefix(token, voicegrant.Prefix) {
		return v.Users.Verify(token)
	}
	denied := apperr.Unauthorized("This call's access has ended.")
	if v.Grants == nil {
		return authn.User{}, denied
	}
	g, err := v.Grants.Verify(token)
	if err != nil {
		return authn.User{}, denied.Wrap(err)
	}
	id, err := uuid.Parse(g.UserID)
	if err != nil {
		return authn.User{}, denied.Wrap(err)
	}
	return authn.User{ID: id, ExpiresAt: time.Unix(g.ExpiresAt, 0), DeviceScope: g.DeviceID}, nil
}
