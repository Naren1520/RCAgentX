// Package devices manages the laptops paired to an account.
package devices

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/page"
	"rcagentx/packages/common/secret"
)

// Device is a paired laptop as shown to its owner. The token hash never
// leaves the store.
type Device struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Platform   string     `json:"platform"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

var platforms = map[string]bool{"windows": true, "darwin": true, "linux": true}

// CleanName trims a device name and rejects control characters.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return "", apperr.Invalid("Device name must be between 1 and 64 characters.")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", apperr.Invalid("Device name contains characters that are not allowed.")
		}
	}
	return name, nil
}

// ValidPlatform reports whether p is a supported operating system.
func ValidPlatform(p string) bool { return platforms[p] }

// Store is the Postgres access for devices.
type Store struct {
	db *pgxpool.Pool
}

func NewStore(db *pgxpool.Pool) *Store { return &Store{db: db} }

const deviceColumns = `id::text, name, platform, created_at, last_seen_at`

func scanDevice(row pgx.Row) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.Name, &d.Platform, &d.CreatedAt, &d.LastSeenAt)
	return d, err
}

// ListByUser returns up to limit devices after the cursor, oldest first. It
// fetches one extra row so the caller can tell whether there are more.
func (s *Store) ListByUser(ctx context.Context, userID string, req page.Request) ([]Device, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if req.After.IsZero() {
		rows, err = s.db.Query(ctx,
			`select `+deviceColumns+` from public.devices
			  where user_id = $1::uuid and revoked_at is null
			  order by created_at, id limit $2`, userID, req.Limit+1)
	} else {
		rows, err = s.db.Query(ctx,
			`select `+deviceColumns+` from public.devices
			  where user_id = $1::uuid and revoked_at is null
			    and (created_at, id) > ($3, $4::uuid)
			  order by created_at, id limit $2`, userID, req.Limit+1, req.After.At, req.After.ID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CountActive(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx,
		`select count(*) from public.devices where user_id = $1::uuid and revoked_at is null`, userID).Scan(&n)
	return n, err
}

func (s *Store) Rename(ctx context.Context, userID, id, name string) (Device, error) {
	return scanDevice(s.db.QueryRow(ctx,
		`update public.devices set name = $3
		  where id = $2::uuid and user_id = $1::uuid and revoked_at is null
		  returning `+deviceColumns, userID, id, name))
}

func (s *Store) Revoke(ctx context.Context, userID, id string) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`update public.devices set revoked_at = now()
		  where id = $2::uuid and user_id = $1::uuid and revoked_at is null`, userID, id)
	return tag.RowsAffected() > 0, err
}

// RevokeByToken revokes the device that holds this token. It is how a laptop
// signs itself out: the token proves which device is asking.
func (s *Store) RevokeByToken(ctx context.Context, tokenHash []byte) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`update public.devices set revoked_at = now() where token_hash = $1 and revoked_at is null`, tokenHash)
	return tag.RowsAffected() > 0, err
}

// InsertTx creates a device inside another feature's transaction (pairing).
func InsertTx(ctx context.Context, tx pgx.Tx, userID, name, platform string, tokenHash []byte) (string, error) {
	var id string
	err := tx.QueryRow(ctx,
		`insert into public.devices (user_id, name, platform, token_hash)
		 values ($1::uuid, $2, $3, $4) returning id::text`, userID, name, platform, tokenHash).Scan(&id)
	return id, err
}

// Service holds the device rules. Every method is scoped to the calling user,
// so one account can never read or change another account's devices.
type Service struct {
	store *Store
}

func NewService(store *Store) *Service { return &Service{store: store} }

// List returns one page of the person's devices and the cursor for the next
// page, or nil when this is the last.
func (s *Service) List(ctx context.Context, userID string, req page.Request) ([]Device, *string, error) {
	out, err := s.store.ListByUser(ctx, userID, req)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	out, next := page.Cut(out, req.Limit, func(d Device) page.Cursor { return page.Cursor{At: d.CreatedAt, ID: d.ID} })
	return out, next, nil
}

func (s *Service) Rename(ctx context.Context, userID, id, name string) (Device, error) {
	name, err := CleanName(name)
	if err != nil {
		return Device{}, err
	}
	d, err := s.store.Rename(ctx, userID, id, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, apperr.NotFound("That device does not exist.")
	}
	if err != nil {
		return Device{}, apperr.Internal(err)
	}
	return d, nil
}

func (s *Service) Revoke(ctx context.Context, userID, id string) error {
	ok, err := s.store.Revoke(ctx, userID, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.NotFound("That device does not exist.")
	}
	return nil
}

// RevokeSelf ends a laptop's own access. An unknown or already revoked token
// gets the same answer as a valid one, so the endpoint cannot be used to test
// whether a token is real.
func (s *Service) RevokeSelf(ctx context.Context, deviceToken string) error {
	if !strings.HasPrefix(deviceToken, secret.DeviceTokenPrefix) {
		return apperr.Unauthorized("A device token is required.")
	}
	if _, err := s.store.RevokeByToken(ctx, secret.Hash(deviceToken)); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// NameFor returns the name of an active device owned by userID.
func (s *Service) NameFor(ctx context.Context, userID, deviceID string) (string, error) {
	var name string
	err := s.store.db.QueryRow(ctx,
		`select name from public.devices where id = $2::uuid and user_id = $1::uuid and revoked_at is null`,
		userID, deviceID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("That device does not exist.")
	}
	if err != nil {
		return "", apperr.Internal(err)
	}
	return name, nil
}
