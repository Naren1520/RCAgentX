// Package deviceauth authenticates laptop daemons by their device token.
package deviceauth

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/secret"
)

// Identity is a verified device and the account that owns it.
type Identity struct {
	DeviceID string
	UserID   string
}

type Store struct {
	db *pgxpool.Pool
}

func NewStore(db *pgxpool.Pool) *Store { return &Store{db: db} }

// Authenticate resolves a device token. Unknown and revoked tokens get the
// same answer.
func (s *Store) Authenticate(ctx context.Context, token string) (Identity, error) {
	denied := apperr.Unauthorized("This laptop is not paired, or its access was removed. Run the pair command again.")
	if !strings.HasPrefix(token, secret.DeviceTokenPrefix) {
		return Identity{}, denied
	}
	var id Identity
	err := s.db.QueryRow(ctx,
		`update public.devices set last_seen_at = now()
		  where token_hash = $1 and revoked_at is null
		  returning id::text, user_id::text`, secret.Hash(token)).Scan(&id.DeviceID, &id.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, denied
	}
	if err != nil {
		return Identity{}, apperr.Internal(err)
	}
	return id, nil
}

// Touch records that the device is still connected and reports whether it is
// still allowed to be. A revoked device returns false.
func (s *Store) Touch(ctx context.Context, deviceID string) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`update public.devices set last_seen_at = now() where id = $1::uuid and revoked_at is null`, deviceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
