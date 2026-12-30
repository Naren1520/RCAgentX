package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/apps/api/internal/billing"
	"rcagentx/apps/api/internal/invoices"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/jobs"
)

// Plans is the part of billing that payments depend on.
type Plans interface {
	PlanForSale(ctx context.Context, id string) (billing.Plan, error)
}

// Invoicer issues the invoice for a payment. Issuing twice for the same
// payment must be harmless.
type Invoicer interface {
	Issue(ctx context.Context, c invoices.Charge) error
}

// Enqueuer adds background jobs. It is the part of the job queue payments uses.
type Enqueuer interface {
	Enqueue(ctx context.Context, x jobs.Execer, kind string, payload any, opts jobs.EnqueueOptions) error
}

// JobIssueInvoice is the job that makes the invoice for one payment.
const JobIssueInvoice = "payments.issue_invoice"

// invoiceJob is JobIssueInvoice's payload. It names things at Razorpay; the
// amounts are read from Razorpay when the job runs.
type invoiceJob struct {
	Subscription string `json:"subscription"`
	Payment      string `json:"payment"`
}

type Service struct {
	cfg      Config
	db       *pgxpool.Pool
	rz       Gateway
	plans    Plans
	invoices Invoicer
	jobs     Enqueuer
	wake     func()
}

// UseJobs makes invoices be issued by a background job instead of inside the
// request that heard about the payment. wake nudges the worker in this process.
func (s *Service) UseJobs(q Enqueuer, wake func()) {
	s.jobs, s.wake = q, wake
}

// queueInvoice schedules the invoice for a payment. Adding it twice for the
// same payment is harmless.
func (s *Service) queueInvoice(ctx context.Context, subscription, payment string) error {
	if !paymentID.MatchString(payment) {
		return nil
	}
	err := s.jobs.Enqueue(ctx, nil, JobIssueInvoice, invoiceJob{Subscription: subscription, Payment: payment},
		jobs.EnqueueOptions{DedupeKey: payment, MaxAttempts: 12})
	if err == nil && s.wake != nil {
		s.wake()
	}
	return err
}

// IssueInvoiceJob is the handler for JobIssueInvoice.
func (s *Service) IssueInvoiceJob(ctx context.Context, job jobs.Job) error {
	var in invoiceJob
	if err := json.Unmarshal(job.Payload, &in); err != nil || in.Subscription == "" || !paymentID.MatchString(in.Payment) {
		return jobs.Permanent(errors.New("payments: invoice job has a bad payload"))
	}
	sub, err := s.rz.GetSubscription(ctx, in.Subscription)
	if err != nil {
		return fmt.Errorf("fetch subscription: %w", err)
	}
	return s.bill(ctx, sub, in.Payment)
}

func NewService(cfg Config, db *pgxpool.Pool, rz Gateway, plans Plans, inv Invoicer) *Service {
	return &Service{cfg: cfg, db: db, rz: rz, plans: plans, invoices: inv}
}

// bill issues the invoice for a payment on a subscription. The amount and
// date are read from Razorpay, never taken from the browser.
func (s *Service) bill(ctx context.Context, sub Subscription, payment string) error {
	userID := sub.notes()["user_id"]
	if !paymentID.MatchString(payment) || uuid.Validate(userID) != nil {
		return nil
	}
	p, err := s.rz.GetPayment(ctx, payment)
	if err != nil {
		return err
	}
	if !p.Captured() {
		return nil // nothing was paid, so there is nothing to invoice
	}
	c := invoices.Charge{
		UserID: userID, PaymentID: p.ID, ProviderRef: sub.ID, PlanID: sub.notes()["plan_id"],
		AmountMinor: p.Amount, Currency: strings.ToUpper(p.Currency), PaidAt: time.Unix(p.CreatedAt, 0),
	}
	if sub.CurrentStart > 0 && sub.CurrentEnd > sub.CurrentStart {
		c.PeriodStart, c.PeriodEnd = time.Unix(sub.CurrentStart, 0), time.Unix(sub.CurrentEnd, 0)
	}
	return s.invoices.Issue(ctx, c)
}

func (s *Service) Enabled() bool { return s.cfg.Enabled() }

var (
	errOff      = apperr.New(http.StatusServiceUnavailable, "payments_unavailable", "Paying for a plan is not available right now.")
	errProvider = apperr.New(http.StatusBadGateway, "payments_unavailable", "The payment service did not answer. Nothing was charged. Try again in a moment.")

	// Ids as Razorpay writes them. Checked before they go into a URL or a query.
	subscriptionID = regexp.MustCompile(`^sub_[A-Za-z0-9]{6,40}$`)
	paymentID      = regexp.MustCompile(`^pay_[A-Za-z0-9]{6,40}$`)
)

// Checkout is what the browser needs to open Razorpay's payment window.
type Checkout struct {
	KeyID          string `json:"key_id"`
	SubscriptionID string `json:"subscription_id"`
	PlanName       string `json:"plan_name"`
	Description    string `json:"description"`
	PriceMinor     int    `json:"price_minor"`
	Currency       string `json:"currency"`
}

// lockUser makes changes to one person's subscription happen one at a time.
func lockUser(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "subscription:"+userID)
	return err
}

// Start prepares a payment for a plan. Nothing is charged and nothing changes
// for the account until Razorpay confirms the payment.
func (s *Service) Start(ctx context.Context, userID, planID string) (Checkout, error) {
	if !s.Enabled() {
		return Checkout{}, errOff
	}
	plan, err := s.plans.PlanForSale(ctx, planID)
	if err != nil {
		return Checkout{}, err
	}

	// Paying again for a plan that still has paid time would charge twice
	// for the same days.
	var stopped bool
	err = s.db.QueryRow(ctx,
		`select cancel_at_period_end from public.subscriptions
		  where user_id = $1::uuid and plan_id = $2 and source = 'payment' and status = 'active'
		    and current_period_end > now()`, userID, plan.ID).Scan(&stopped)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Checkout{}, apperr.Internal(err)
	}
	if err == nil && stopped {
		return Checkout{}, apperr.Conflict("You have the " + plan.Name + " plan until the end of the time you paid for. You can get it again after that.")
	}
	if err == nil {
		return Checkout{}, apperr.Conflict("You are already paying for the " + plan.Name + " plan.")
	}

	rzPlan, err := s.razorpayPlan(ctx, plan)
	if err != nil {
		return Checkout{}, err
	}
	// The notes are how a payment is tied to an account. They are set here,
	// on our server, and cannot be changed from the browser.
	sub, err := s.rz.CreateSubscription(ctx, rzPlan, map[string]string{"user_id": userID, "plan_id": plan.ID})
	if err != nil {
		slog.Error("razorpay: create subscription", "err", err)
		return Checkout{}, errProvider.Wrap(err)
	}
	return Checkout{
		KeyID: s.cfg.KeyID, SubscriptionID: sub.ID, PlanName: plan.Name, Description: plan.Description,
		PriceMinor: plan.PriceMinor, Currency: plan.Currency,
	}, nil
}

// razorpayPlan returns the Razorpay plan that charges this plan's current
// price, creating one if the price has changed since the last one was made.
func (s *Service) razorpayPlan(ctx context.Context, plan billing.Plan) (string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The row lock stops two first-time buyers creating two Razorpay plans.
	var (
		id, currency *string
		amount       *int
		price        int
		planCurrency string
		name, desc   string
	)
	err = tx.QueryRow(ctx,
		`select razorpay_plan_id, razorpay_plan_amount, razorpay_plan_currency, price_minor, currency, name, description
		   from public.plans where id = $1 and archived_at is null for update`, plan.ID).
		Scan(&id, &amount, &currency, &price, &planCurrency, &name, &desc)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("That plan is not available.")
	}
	if err != nil {
		return "", apperr.Internal(err)
	}
	if price != plan.PriceMinor || planCurrency != plan.Currency {
		// The price was edited a moment ago; the person saw the old one.
		return "", apperr.Conflict("The price of this plan has just changed. Reload the page to see it.")
	}
	if id != nil && amount != nil && currency != nil && *amount == price && *currency == planCurrency {
		return *id, nil
	}
	created, err := s.rz.CreatePlan(ctx, "RCAgentX "+name, desc, price, planCurrency)
	if err != nil {
		slog.Error("razorpay: create plan", "plan", plan.ID, "err", err)
		return "", errProvider.Wrap(err)
	}
	if _, err := tx.Exec(ctx,
		`update public.plans set razorpay_plan_id = $2, razorpay_plan_amount = $3, razorpay_plan_currency = $4 where id = $1`,
		plan.ID, created, price, planCurrency); err != nil {
		return "", apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", apperr.Internal(err)
	}
	return created, nil
}

// Confirm is called by the browser when Razorpay's window reports success,
// so the plan shows at once instead of when the webhook arrives. The browser
// is not trusted: the signature proves checkout completed, and the state is
// read from Razorpay itself.
//
// It reports whether the plan is active yet. Razorpay can take a moment to
// mark a subscription as paid; the webhook finishes the job when it does.
func (s *Service) Confirm(ctx context.Context, userID, payment, subscription, signature string) (bool, error) {
	active, err := s.confirm(ctx, userID, payment, subscription, signature)
	return active, err
}

func (s *Service) confirm(ctx context.Context, userID, payment, subscription, signature string) (bool, error) {
	if !s.Enabled() {
		return false, errOff
	}
	if !paymentID.MatchString(payment) || !subscriptionID.MatchString(subscription) ||
		!validCheckout(s.cfg.KeySecret, payment, subscription, signature) {
		return false, apperr.Invalid("That payment could not be verified. If you were charged, your plan will update within a few minutes.")
	}
	sub, err := s.rz.GetSubscription(ctx, subscription)
	if err != nil {
		slog.Error("razorpay: fetch subscription", "err", err)
		return false, errProvider.Wrap(err)
	}
	if sub.notes()["user_id"] != userID {
		return false, apperr.Forbidden("That payment belongs to another account.")
	}
	if err := s.sync(ctx, sub, "checkout"); err != nil {
		return false, err
	}
	var active bool
	err = s.db.QueryRow(ctx,
		`select exists (select 1 from public.subscriptions
		   where user_id = $1::uuid and provider_ref = $2 and status = 'active')`, userID, sub.ID).Scan(&active)
	if err != nil {
		return false, apperr.Internal(err)
	}
	// The signature ties this payment to this subscription. If the invoice
	// cannot be made right now, Razorpay's event makes it shortly.
	if s.jobs != nil {
		if err := s.queueInvoice(ctx, sub.ID, payment); err != nil {
			slog.Error("payments: queue invoice at checkout", "err", err)
		}
	} else if err := s.bill(ctx, sub, payment); err != nil {
		slog.Error("payments: issue invoice at checkout", "err", err)
	}
	return active, nil
}

// Cancel stops the person's paid plan from renewing. They keep it until the
// end of the period they have paid for.
func (s *Service) Cancel(ctx context.Context, userID string) error {
	if !s.Enabled() {
		return errOff
	}
	var ref string
	err := s.db.QueryRow(ctx,
		`select provider_ref from public.subscriptions
		  where user_id = $1::uuid and source = 'payment' and status = 'active' and provider_ref <> ''`, userID).Scan(&ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("You are not paying for a plan.")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	if err := s.rz.CancelSubscription(ctx, ref, true); err != nil {
		slog.Error("razorpay: cancel subscription", "err", err)
		return errProvider.Wrap(err)
	}
	// Marked here as well, so the page says "ends on" straight away.
	if _, err := s.db.Exec(ctx,
		`update public.subscriptions set cancel_at_period_end = true, updated_at = now()
		  where user_id = $1::uuid and provider_ref = $2`, userID, ref); err != nil {
		return apperr.Internal(err)
	}
	sub, err := s.rz.GetSubscription(ctx, ref)
	if err != nil {
		return nil // already cancelled at Razorpay; the webhook brings the rest
	}
	return s.sync(ctx, sub, "cancel requested")
}

// Event handles one webhook from Razorpay. An error makes Razorpay send it
// again later.
func (s *Service) Event(ctx context.Context, eventID string, body []byte, signature string) error {
	if !s.Enabled() {
		return apperr.NotFound("No such endpoint.")
	}
	if !validWebhook(s.cfg.WebhookSecret, body, signature) {
		return apperr.Unauthorized("The event's signature is not valid.")
	}
	var event struct {
		Event   string `json:"event"`
		Payload struct {
			Subscription struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"subscription"`
			// Present when the event is about a charge.
			Payment struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return apperr.Invalid("The event is not valid JSON.")
	}
	ref := event.Payload.Subscription.Entity.ID
	if !subscriptionID.MatchString(ref) {
		return nil // not about a subscription: nothing for us to do
	}
	if eventID == "" || len(eventID) > 200 {
		return apperr.Invalid("The event has no id.")
	}

	var seen bool
	if err := s.db.QueryRow(ctx, `select exists (select 1 from public.payment_events where id = $1)`, eventID).Scan(&seen); err != nil {
		return apperr.Internal(err)
	}
	if seen {
		return nil
	}
	// Events can arrive late or out of order, so what the event says is not
	// used. The subscription's state right now is read from Razorpay.
	// Razorpay waits five seconds for our answer, then sends the event again.
	fetchCtx, done := context.WithTimeout(ctx, 4*time.Second)
	sub, err := s.rz.GetSubscription(fetchCtx, ref)
	done()
	if err != nil {
		slog.Error("razorpay: fetch subscription for event", "event", event.Event, "err", err)
		return errProvider.Wrap(err)
	}
	if err := s.sync(ctx, sub, event.Event); err != nil {
		return err
	}
	// The event is signed, so the payment it names is one on this
	// subscription. A failure here makes Razorpay send the event again.
	if pay := event.Payload.Payment.Entity.ID; pay != "" && s.jobs != nil {
		// Queued, so Razorpay gets its answer quickly and the invoice is
		// retried on its own if anything it needs is down.
		if err := s.queueInvoice(ctx, sub.ID, pay); err != nil {
			slog.Error("payments: queue invoice", "event", event.Event, "err", err)
			return apperr.Internal(err)
		}
	} else if pay != "" {
		if err := s.bill(ctx, sub, pay); err != nil {
			slog.Error("payments: issue invoice", "event", event.Event, "err", err)
			return errProvider.Wrap(err)
		}
	}
	var user *string
	if id := sub.notes()["user_id"]; uuid.Validate(id) == nil {
		user = &id
	}
	// Recorded last: if anything above failed, the retry handles it again.
	if _, err := s.db.Exec(ctx,
		`insert into public.payment_events (id, event, provider_ref, user_id)
		 values ($1, $2, $3, (select id from auth.users where id = $4::uuid))
		 on conflict (id) do nothing`, eventID, truncate(event.Event, 80), ref, user); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// sync makes the account's subscription here match the one at Razorpay.
func (s *Service) sync(ctx context.Context, sub Subscription, note string) error {
	userID, planID := sub.notes()["user_id"], sub.notes()["plan_id"]
	if uuid.Validate(userID) != nil || planID == "" {
		return nil // not one of ours
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockUser(ctx, tx, userID); err != nil {
		return apperr.Internal(err)
	}

	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from auth.users where id = $1::uuid)`, userID).Scan(&exists); err != nil {
		return apperr.Internal(err)
	}
	if !exists {
		return nil // the account was deleted
	}

	var (
		curRef, curSource, curStatus *string
		curEnd                       *time.Time
	)
	err = tx.QueryRow(ctx,
		`select provider_ref, source, status, current_period_end from public.subscriptions where user_id = $1::uuid`,
		userID).Scan(&curRef, &curSource, &curStatus, &curEnd)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return apperr.Internal(err)
	}
	isCurrent := curRef != nil && *curRef == sub.ID

	now := time.Now()
	periodEnd := time.Unix(sub.CurrentEnd, 0)
	paidThrough := sub.CurrentEnd > 0 && periodEnd.After(now)

	// What the person should have, from Razorpay's point of view.
	status, cancelled := "", false
	switch sub.Status {
	case rzActive:
		status = "active"
	case rzPending:
		// A renewal failed and Razorpay is retrying. The period already paid
		// for still counts; nothing is extended.
		status = "active"
	case rzCancelled, rzCompleted, rzExpired, rzHalted, rzPaused:
		// Over, but time already paid for is still theirs.
		if paidThrough && sub.PaidCount > 0 {
			status, cancelled = "active", true
		} else {
			status = "canceled"
		}
	default: // created, authenticated: not paid yet
		return nil
	}

	if !isCurrent {
		if status != "active" || cancelled || !paidThrough {
			return nil // an old or unpaid subscription: it must not replace the current one
		}
		// A newly paid subscription replaces whatever the account had. If
		// that was another paid one, it is cancelled at Razorpay so the
		// person is not charged twice.
		if curRef != nil && *curRef != "" && curSource != nil && *curSource == "payment" {
			if _, err := tx.Exec(ctx,
				`insert into public.payment_cancellations (provider_ref) values ($1) on conflict do nothing`, *curRef); err != nil {
				return apperr.Internal(err)
			}
		}
	}

	var end *time.Time
	if sub.CurrentEnd > 0 {
		end = &periodEnd
	}
	// The price is fixed when the subscription is first recorded.
	_, err = tx.Exec(ctx,
		`insert into public.subscriptions
		   (user_id, plan_id, status, current_period_start, current_period_end, source, provider_ref,
		    cancel_at_period_end, price_minor, currency, updated_at)
		 select $1::uuid, p.id, $3, coalesce(to_timestamp(nullif($4::bigint, 0)), now()), $5, 'payment', $6,
		        $7, coalesce(p.razorpay_plan_amount, p.price_minor), coalesce(p.razorpay_plan_currency, p.currency), now()
		   from public.plans p where p.id = $2
		 on conflict (user_id) do update set
		   plan_id = excluded.plan_id, status = excluded.status,
		   current_period_start = excluded.current_period_start, current_period_end = excluded.current_period_end,
		   source = 'payment',
		   cancel_at_period_end = excluded.cancel_at_period_end
		     or (public.subscriptions.provider_ref = excluded.provider_ref and public.subscriptions.cancel_at_period_end),
		   price_minor = case when public.subscriptions.provider_ref = excluded.provider_ref and public.subscriptions.price_minor is not null
		                      then public.subscriptions.price_minor else excluded.price_minor end,
		   currency = case when public.subscriptions.provider_ref = excluded.provider_ref and public.subscriptions.currency is not null
		                   then public.subscriptions.currency else excluded.currency end,
		   provider_ref = excluded.provider_ref, updated_at = now()`,
		userID, planID, status, sub.CurrentStart, end, sub.ID, cancelled)
	if err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx,
		`insert into public.subscription_history (user_id, plan_id, status, source, provider_ref, note)
		 values ($1::uuid, $2, $3, 'payment', $4, $5)`,
		userID, planID, status, sub.ID, truncate(note+" ("+sub.Status+")", 120)); err != nil {
		return apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// Sweep cancels, at Razorpay, the subscriptions that were replaced or that an
// administrator removed. It runs until ctx ends. Several API copies can run
// it at once: each takes different rows.
func (s *Service) Sweep(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		s.sweepOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) sweepOnce(ctx context.Context) {
	for range 20 {
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return
		}
		var ref string
		// Later attempts wait longer, up to an hour apart.
		err = tx.QueryRow(ctx,
			`select provider_ref from public.payment_cancellations
			  where done_at is null and requested_at + least(attempts * attempts, 60) * interval '1 minute' <= now()
			  order by requested_at limit 1 for update skip locked`).Scan(&ref)
		if err != nil {
			_ = tx.Rollback(ctx)
			if !errors.Is(err, pgx.ErrNoRows) {
				slog.Error("payments: read cancellations", "err", err)
			}
			return
		}
		cancelErr := errors.New("not a razorpay subscription id")
		if subscriptionID.MatchString(ref) {
			cancelErr = s.rz.CancelSubscription(ctx, ref, false)
		}
		if cancelErr == nil {
			_, err = tx.Exec(ctx, `update public.payment_cancellations set done_at = now(), last_error = null where provider_ref = $1`, ref)
		} else {
			slog.Error("razorpay: cancel a replaced subscription", "err", cancelErr)
			_, err = tx.Exec(ctx,
				`update public.payment_cancellations set attempts = attempts + 1, last_error = $2 where provider_ref = $1`,
				ref, truncate(cancelErr.Error(), 300))
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			return
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
