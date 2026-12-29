// Package pairing links a laptop daemon to an account.
//
// It follows the OAuth 2.0 device authorization grant (RFC 8628):
//
//  1. The daemon calls Start and gets a short code plus a secret poll token.
//  2. The signed-in user types the code into the website (Claim).
//  3. The daemon, polling with its poll token, receives a device token once.
//
// The code alone is useless to an attacker: it only lets a signed-in user
// attach the waiting laptop to their own account, and the device token is
// released only to whoever holds the poll token.
package pairing

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/apps/api/internal/devices"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/secret"
)

const (
	codeTTL      = 10 * time.Minute
	pollInterval = 3 // seconds the daemon should wait between polls
)

// StartResult is returned to the daemon.
type StartResult struct {
	Code      string `json:"code"`
	PollToken string `json:"poll_token"`
	VerifyURL string `json:"verify_url"`
	// VerifyURLComplete opens the website with the code filled in, for apps
	// that can open a browser. The user still has to confirm it there.
	VerifyURLComplete string `json:"verify_url_complete"`
	ExpiresIn         int    `json:"expires_in"`
	Interval          int    `json:"interval"`
}

// PollResult is "pending" until the user approves, then carries the token.
type PollResult struct {
	Status      string `json:"status"`
	DeviceID    string `json:"device_id,omitempty"`
	DeviceToken string `json:"device_token,omitempty"`
}

// ClaimResult tells the user which laptop they just approved.
type ClaimResult struct {
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

// Capacity is the part of the devices feature that pairing depends on.
type Capacity interface {
	EnsureCapacity(ctx context.Context, userID string) error
}

type Service struct {
	db       *pgxpool.Pool
	capacity Capacity
	webURL   string
}

func NewService(db *pgxpool.Pool, capacity Capacity, webURL string) *Service {
	return &Service{db: db, capacity: capacity, webURL: strings.TrimRight(webURL, "/")}
}

// Start creates a pending pairing request.
func (s *Service) Start(ctx context.Context, deviceName, platform string) (StartResult, error) {
	name, err := devices.CleanName(deviceName)
	if err != nil {
		return StartResult{}, err
	}
	if !devices.ValidPlatform(platform) {
		return StartResult{}, apperr.Invalid("Unsupported platform.")
	}
	pollToken, err := secret.NewToken(secret.PollTokenPrefix)
	if err != nil {
		return StartResult{}, apperr.Internal(err)
	}

	// The code is short, so retry on the rare collision with a live code.
	for attempt := 0; attempt < 5; attempt++ {
		code, err := secret.NewPairingCode()
		if err != nil {
			return StartResult{}, apperr.Internal(err)
		}
		_, err = s.db.Exec(ctx,
			`insert into public.pairing_requests (code, poll_hash, device_name, platform, expires_at)
			 values ($1, $2, $3, $4, now() + make_interval(secs => $5))`,
			code, secret.Hash(pollToken), name, platform, codeTTL.Seconds())
		if err == nil {
			return StartResult{
				Code:              code,
				PollToken:         pollToken,
				VerifyURL:         s.webURL + "/pair",
				VerifyURLComplete: s.webURL + "/pair?code=" + code,
				ExpiresIn:         int(codeTTL.Seconds()),
				Interval:          pollInterval,
			}, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue
		}
		return StartResult{}, apperr.Internal(err)
	}
	return StartResult{}, apperr.Internal(errors.New("pairing: could not allocate a unique code"))
}

const invalidCode = "That code is not valid or has expired. Start again on the laptop for a new one."

// Lookup tells a signed-in user which laptop a code belongs to, without
// approving it, so the website can ask "connect this laptop?" first.
func (s *Service) Lookup(ctx context.Context, typedCode string) (ClaimResult, error) {
	code := secret.NormalizeCode(typedCode)
	if len(code) != 8 {
		return ClaimResult{}, apperr.Invalid("Enter the 8 character code shown on your laptop.")
	}
	var res ClaimResult
	err := s.db.QueryRow(ctx,
		`select device_name, platform from public.pairing_requests
		  where code = $1 and status = 'pending' and expires_at > now()`, code).Scan(&res.DeviceName, &res.Platform)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClaimResult{}, apperr.NotFound(invalidCode)
	}
	if err != nil {
		return ClaimResult{}, apperr.Internal(err)
	}
	return res, nil
}

// Claim attaches a pending request to the signed-in user.
func (s *Service) Claim(ctx context.Context, userID, typedCode string) (ClaimResult, error) {
	code := secret.NormalizeCode(typedCode)
	if len(code) != 8 {
		return ClaimResult{}, apperr.Invalid("Enter the 8 character code shown on your laptop.")
	}
	if err := s.capacity.EnsureCapacity(ctx, userID); err != nil {
		return ClaimResult{}, err
	}

	var res ClaimResult
	err := s.db.QueryRow(ctx,
		`update public.pairing_requests
		    set status = 'claimed', user_id = $1::uuid
		  where code = $2 and status = 'pending' and expires_at > now()
		  returning device_name, platform`, userID, code).Scan(&res.DeviceName, &res.Platform)
	if errors.Is(err, pgx.ErrNoRows) {
		// Same answer for unknown, expired and already used codes.
		return ClaimResult{}, apperr.NotFound(invalidCode)
	}
	if err != nil {
		return ClaimResult{}, apperr.Internal(err)
	}
	return res, nil
}

// Poll returns the device token exactly once, after the user has claimed.
func (s *Service) Poll(ctx context.Context, pollToken string) (PollResult, error) {
	if !strings.HasPrefix(pollToken, secret.PollTokenPrefix) {
		return PollResult{}, apperr.Unauthorized("Unknown pairing request.")
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return PollResult{}, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		id, status, name, platform string
		userID                     *string
		expired                    bool
	)
	err = tx.QueryRow(ctx,
		`select id::text, status, device_name, platform, user_id::text, expires_at <= now()
		   from public.pairing_requests where poll_hash = $1 for update`,
		secret.Hash(pollToken)).Scan(&id, &status, &name, &platform, &userID, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return PollResult{}, apperr.Unauthorized("Unknown pairing request.")
	}
	if err != nil {
		return PollResult{}, apperr.Internal(err)
	}

	switch {
	case status == "consumed":
		return PollResult{}, apperr.Gone("This pairing request was already used.")
	case status == "pending" && expired:
		return PollResult{}, apperr.Gone("The code expired before it was approved. Start again on the laptop.")
	case status == "pending":
		return PollResult{Status: "pending"}, nil
	case userID == nil:
		return PollResult{}, apperr.Internal(errors.New("pairing: claimed request has no user"))
	}

	deviceToken, err := secret.NewToken(secret.DeviceTokenPrefix)
	if err != nil {
		return PollResult{}, apperr.Internal(err)
	}
	deviceID, err := devices.InsertTx(ctx, tx, *userID, name, platform, secret.Hash(deviceToken))
	if err != nil {
		return PollResult{}, apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx,
		`update public.pairing_requests set status = 'consumed', device_id = $2::uuid where id = $1::uuid`,
		id, deviceID); err != nil {
		return PollResult{}, apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PollResult{}, apperr.Internal(err)
	}
	return PollResult{Status: "approved", DeviceID: deviceID, DeviceToken: deviceToken}, nil
}

// Sweep deletes finished and expired requests until ctx is cancelled.
func (s *Service) Sweep(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.db.Exec(ctx,
				`delete from public.pairing_requests where expires_at < now() - interval '1 hour'`); err != nil {
				slog.Warn("pairing sweep failed", "err", err)
			}
		}
	}
}
