// Package billing decides what each account may use: how many laptops it can
// connect and how much hosted voice time it has left this month. The numbers
// come from the plans and settings tables, which the admin app edits, so
// limits and prices change without a deploy.
package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/cache"
)

// cacheFor is how long plans and settings are reused before being read again.
// Every API copy keeps its own, so a change in the admin app reaches all of
// them within this time.
const cacheFor = 30 * time.Second

// Plan is what an account on it gets.
type Plan struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	PriceMinor           int    `json:"price_minor"` // per month, in the currency's smallest unit
	Currency             string `json:"currency"`
	MaxDevices           int    `json:"max_devices"`
	VoiceMinutesPerMonth int    `json:"voice_minutes_per_month"`
	MaxCallMinutes       int    `json:"max_call_minutes"`

	isPublic, isDefault, archived bool
}

// Usage is what an account has used in the current calendar month (UTC).
type Usage struct {
	Devices      int       `json:"devices"`
	VoiceSeconds int       `json:"voice_seconds"`
	PeriodEnd    time.Time `json:"period_end"` // when the voice allowance starts again
}

// Account is one person's plan and usage.
type Account struct {
	Plan  Plan  `json:"plan"`
	Usage Usage `json:"usage"`
	// VoiceEnabled is false when hosted voice is switched off for everyone.
	VoiceEnabled bool `json:"voice_enabled"`
	// PlanEndsAt is set when the plan was given for a limited time.
	PlanEndsAt *time.Time `json:"plan_ends_at,omitempty"`
	// Paid is set when the person pays for the plan themselves.
	Paid *Paid `json:"paid,omitempty"`
}

// Paid describes a plan the person pays for each month.
type Paid struct {
	PriceMinor int    `json:"price_minor"`
	Currency   string `json:"currency"`
	// Cancelled means it will not renew: the plan ends at PeriodEnd.
	Cancelled bool `json:"cancelled"`
	// PeriodEnd is the next renewal, or the end if cancelled.
	PeriodEnd *time.Time `json:"period_end,omitempty"`
}

// PlanForSale returns a plan people can pay for, or an error saying why not.
func (s *Service) PlanForSale(ctx context.Context, id string) (Plan, error) {
	c, err := s.catalog(ctx)
	if err != nil {
		return Plan{}, apperr.Internal(err)
	}
	p, ok := c.plans[id]
	if !ok || p.archived || !p.isPublic {
		return Plan{}, apperr.NotFound("That plan is not available.")
	}
	if p.PriceMinor <= 0 || p.isDefault {
		return Plan{}, apperr.Invalid("That plan is free, so there is nothing to pay for.")
	}
	return p, nil
}

// VoiceSecondsLeft is the hosted voice time the account can still use.
func (a Account) VoiceSecondsLeft() int {
	if !a.VoiceEnabled {
		return 0
	}
	return max(0, a.Plan.VoiceMinutesPerMonth*60-a.Usage.VoiceSeconds)
}

type catalog struct {
	plans        map[string]Plan
	ordered      []Plan
	defaultID    string
	voiceEnabled bool
	loadedAt     time.Time
}

type Service struct {
	db *pgxpool.Pool
	// shared holds answers every instance of the API can reuse.
	shared cache.Store

	mu  sync.Mutex
	cat *catalog
}

// NewService takes the cache the price list is kept in. nil means none.
func NewService(db *pgxpool.Pool, shared cache.Store) *Service {
	return &Service{db: db, shared: shared}
}

// catalog returns the plans and settings, reading them again when stale. If
// the database cannot be read, the last known copy keeps being used: a blip
// must not lock everyone out, and limits do not loosen because of it.
func (s *Service) catalog(ctx context.Context) (*catalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cat != nil && time.Since(s.cat.loadedAt) < cacheFor {
		return s.cat, nil
	}
	fresh, err := s.load(ctx)
	if err != nil {
		if s.cat != nil {
			return s.cat, nil
		}
		return nil, err
	}
	s.cat = fresh
	return fresh, nil
}

func (s *Service) load(ctx context.Context) (*catalog, error) {
	rows, err := s.db.Query(ctx,
		`select id, name, description, price_minor, currency, max_devices,
		        voice_minutes_per_month, max_call_minutes, is_public, is_default, archived_at is not null
		   from public.plans order by sort_order, price_minor, id`)
	if err != nil {
		return nil, fmt.Errorf("load plans: %w", err)
	}
	defer rows.Close()

	c := &catalog{plans: map[string]Plan{}, voiceEnabled: true, loadedAt: time.Now()}
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.PriceMinor, &p.Currency, &p.MaxDevices,
			&p.VoiceMinutesPerMonth, &p.MaxCallMinutes, &p.isPublic, &p.isDefault, &p.archived); err != nil {
			return nil, fmt.Errorf("load plans: %w", err)
		}
		c.plans[p.ID] = p
		c.ordered = append(c.ordered, p)
		if p.isDefault {
			c.defaultID = p.ID
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load plans: %w", err)
	}
	if c.defaultID == "" {
		return nil, errors.New("no default plan is set; mark one plan as the default in the admin app")
	}

	// A missing or malformed setting keeps voice on, the documented default.
	var enabled *bool
	err = s.db.QueryRow(ctx,
		`select case when jsonb_typeof(value) = 'boolean' then (value #>> '{}')::boolean end
		   from public.app_settings where key = 'voice_enabled'`).Scan(&enabled)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if enabled != nil {
		c.voiceEnabled = *enabled
	}
	return c, nil
}

// PublicPlans lists the plans shown to everyone, cheapest first.
//
// This is the most requested thing the API serves (every visit to the home
// page and the account page), so the list is kept in the shared cache.
// Changes made in the admin console show within cacheFor.
func (s *Service) PublicPlans(ctx context.Context) ([]Plan, error) {
	if s.shared == nil {
		return s.publicPlans(ctx)
	}
	return cache.Fetch(ctx, s.shared, "billing:public-plans:v1", cacheFor, s.publicPlans)
}

func (s *Service) publicPlans(ctx context.Context) ([]Plan, error) {
	c, err := s.catalog(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]Plan, 0, len(c.ordered))
	for _, p := range c.ordered {
		if p.isPublic && !p.archived {
			out = append(out, p)
		}
	}
	return out, nil
}

// querier is satisfied by both the pool and a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Account returns the person's plan and this month's usage.
func (s *Service) Account(ctx context.Context, userID string) (Account, error) {
	return s.account(ctx, s.db, userID)
}

func (s *Service) account(ctx context.Context, q querier, userID string) (Account, error) {
	c, err := s.catalog(ctx)
	if err != nil {
		return Account{}, apperr.Internal(err)
	}

	// Anyone without a subscription that is active right now is on the default
	// plan. A paid subscription gets a day's grace past its period, so a
	// renewal that Razorpay reports a little late does not drop the plan.
	var (
		planID, source, currency *string
		endsAt                   *time.Time
		cancels                  *bool
		price                    *int
		acct                     = Account{VoiceEnabled: c.voiceEnabled}
	)
	err = q.QueryRow(ctx,
		`select s.plan_id, s.current_period_end, s.source, s.cancel_at_period_end, s.price_minor, s.currency,
		   (select count(*) from public.devices where user_id = $1::uuid and revoked_at is null)
		   + (select count(*) from public.pairing_requests
		       where user_id = $1::uuid and status = 'claimed' and expires_at > now()),
		   (select coalesce(sum(public.voice_call_seconds(c)), 0) from public.voice_calls c
		     where c.user_id = $1::uuid and c.started_at >= date_trunc('month', now() at time zone 'utc') at time zone 'utc'),
		   (date_trunc('month', now() at time zone 'utc') + interval '1 month') at time zone 'utc'
		 from (select 1) one
		 left join public.subscriptions s
		   on s.user_id = $1::uuid and s.status = 'active'
		  and (s.current_period_end is null
		       or s.current_period_end + case when s.source = 'payment' and not s.cancel_at_period_end
		                                      then interval '1 day' else interval '0' end > now())`,
		userID).Scan(&planID, &endsAt, &source, &cancels, &price, &currency,
		&acct.Usage.Devices, &acct.Usage.VoiceSeconds, &acct.Usage.PeriodEnd)
	if err != nil {
		return Account{}, apperr.Internal(err)
	}

	plan, ok := Plan{}, false
	if planID != nil {
		plan, ok = c.plans[*planID]
	}
	if !ok {
		acct.Plan = c.plans[c.defaultID]
		return acct, nil
	}
	acct.Plan = plan
	if *source == "payment" {
		// What the person pays is what they subscribed at, even if the plan's
		// price has changed since.
		paid := &Paid{PriceMinor: plan.PriceMinor, Currency: plan.Currency, Cancelled: *cancels, PeriodEnd: endsAt}
		if price != nil && currency != nil {
			paid.PriceMinor, paid.Currency = *price, *currency
		}
		acct.Paid = paid
	} else {
		acct.PlanEndsAt = endsAt
	}
	return acct, nil
}

// EnsureCapacity fails when the account already has every laptop its plan
// allows. Laptops that are approved but have not finished connecting count,
// so approving several at once cannot get past the limit.
func (s *Service) EnsureCapacity(ctx context.Context, userID string) error {
	acct, err := s.Account(ctx, userID)
	if err != nil {
		return err
	}
	if acct.Usage.Devices >= acct.Plan.MaxDevices {
		return apperr.New(http.StatusConflict, "device_limit", deviceLimitMessage(acct.Plan))
	}
	return nil
}

func deviceLimitMessage(p Plan) string {
	if p.MaxDevices == 1 {
		return fmt.Sprintf("The %s plan allows one laptop. Remove the one you have, or change plan, to connect another.", p.Name)
	}
	return fmt.Sprintf("The %s plan allows %d laptops. Remove one, or change plan, to connect another.", p.Name, p.MaxDevices)
}

// Call is a hosted voice call that has been allowed to start.
type Call struct {
	MaxSeconds int
	// Replaced are the rooms of this person's earlier calls that were still
	// open. The caller must close them: one person has one call at a time.
	Replaced []string
}

// StartCall records a new hosted voice call and says how long it may last:
// the plan's call length, or what is left of the month's allowance if that is
// less. Calls by one person are handled one at a time, so two started at the
// same moment cannot both spend the same remaining minutes.
func (s *Service) StartCall(ctx context.Context, userID, deviceID, room string) (Call, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Call{}, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "voice:"+userID); err != nil {
		return Call{}, apperr.Internal(err)
	}

	// An earlier call that never reported its end is closed now, which also
	// stops it counting any further.
	var call Call
	rows, err := tx.Query(ctx,
		`update public.voice_calls set ended_at = now()
		  where user_id = $1::uuid and ended_at is null
		    and started_at + make_interval(secs => max_seconds) > now()
		  returning room`, userID)
	if err != nil {
		return Call{}, apperr.Internal(err)
	}
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return Call{}, apperr.Internal(err)
		}
		call.Replaced = append(call.Replaced, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Call{}, apperr.Internal(err)
	}

	acct, err := s.account(ctx, tx, userID)
	if err != nil {
		return Call{}, err
	}
	if !acct.VoiceEnabled {
		return Call{}, apperr.New(http.StatusServiceUnavailable, "voice_unavailable", "Voice calls are switched off at the moment.")
	}
	left := acct.VoiceSecondsLeft()
	if left <= 0 {
		return Call{}, apperr.New(http.StatusPaymentRequired, "voice_limit", voiceLimitMessage(acct))
	}
	call.MaxSeconds = min(left, acct.Plan.MaxCallMinutes*60)

	if _, err := tx.Exec(ctx,
		`insert into public.voice_calls (user_id, device_id, room, max_seconds) values ($1::uuid, $2::uuid, $3, $4)`,
		userID, deviceID, room, call.MaxSeconds); err != nil {
		return Call{}, apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Call{}, apperr.Internal(err)
	}
	return call, nil
}

func voiceLimitMessage(a Account) string {
	when := a.Usage.PeriodEnd.UTC().Format("2 January")
	if a.Plan.VoiceMinutesPerMonth == 0 {
		return fmt.Sprintf("The %s plan does not include voice calls. The free voice mode in your browser still works.", a.Plan.Name)
	}
	return fmt.Sprintf("You have used the %d minutes of voice calls in the %s plan for this month. They start again on %s. The free voice mode in your browser still works.",
		a.Plan.VoiceMinutesPerMonth, a.Plan.Name, when)
}

// CancelCall removes a call that never started, so it costs nothing.
func (s *Service) CancelCall(ctx context.Context, room string) {
	_, _ = s.db.Exec(ctx, `delete from public.voice_calls where room = $1 and ended_at is null`, room)
}

// OwnsOpenCall reports whether room is a call of userID that has not ended.
func (s *Service) OwnsOpenCall(ctx context.Context, userID, room string) (bool, error) {
	var ok bool
	err := s.db.QueryRow(ctx,
		`select exists (select 1 from public.voice_calls where room = $1 and user_id = $2::uuid and ended_at is null)`,
		room, userID).Scan(&ok)
	if err != nil {
		return false, apperr.Internal(err)
	}
	return ok, nil
}

// EndCall stops the clock on a call. Ending one that has already ended, or
// that does not exist, changes nothing.
func (s *Service) EndCall(ctx context.Context, room string) error {
	if _, err := s.db.Exec(ctx,
		`update public.voice_calls set ended_at = now() where room = $1 and ended_at is null`, room); err != nil {
		return apperr.Internal(err)
	}
	return nil
}
