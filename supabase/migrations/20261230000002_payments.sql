-- Paying for a plan through Razorpay.
--
-- The price lives in public.plans and is edited in the admin app. Razorpay
-- needs its own "plan" object with a fixed price, so the API creates one the
-- first time someone pays and again whenever the price here changes. People
-- who already subscribed keep the price they subscribed at until they change
-- plan: Razorpay does not reprice a running subscription.

alter table public.plans
    add column razorpay_plan_id     text,
    add column razorpay_plan_amount integer, -- the price that Razorpay plan charges
    add column razorpay_plan_currency text;

alter table public.subscriptions
    -- The person asked to stop: the plan runs to the end of the paid period.
    add column cancel_at_period_end boolean not null default false,
    -- What this subscription charges each month, fixed when it started.
    add column price_minor integer check (price_minor >= 0),
    add column currency    text check (currency ~ '^[A-Z]{3}$');

-- One subscription at the provider belongs to at most one account.
create unique index subscriptions_provider_ref_idx
    on public.subscriptions (provider_ref) where provider_ref is not null and provider_ref <> '';

-- Every event Razorpay sends is recorded once. Razorpay repeats an event
-- until it is acknowledged, and may deliver events out of order; the unique
-- id makes handling one twice harmless.
create table public.payment_events (
    id          text primary key,               -- Razorpay's event id
    event       text not null,
    provider_ref text,                           -- the subscription it is about
    user_id     uuid references auth.users (id) on delete set null,
    received_at timestamptz not null default now()
);
create index payment_events_ref_idx on public.payment_events (provider_ref, received_at);

-- A history of what each account was on, since subscriptions holds only the
-- current row.
create table public.subscription_history (
    id         bigint generated always as identity primary key,
    user_id    uuid not null references auth.users (id) on delete cascade,
    plan_id    text,
    status     text not null,
    source     text not null,
    provider_ref text,
    note       text not null,                    -- what happened, e.g. 'subscription.charged'
    at         timestamptz not null default now()
);
create index subscription_history_user_idx on public.subscription_history (user_id, at);

-- Subscriptions at Razorpay that must be cancelled there. The admin app adds
-- a row when an administrator replaces or removes a paid subscription; the
-- API does the cancelling, because only it holds the Razorpay keys.
create table public.payment_cancellations (
    provider_ref text primary key,
    requested_at timestamptz not null default now(),
    done_at      timestamptz,
    attempts     integer not null default 0,
    last_error   text
);
create index payment_cancellations_open_idx on public.payment_cancellations (requested_at) where done_at is null;

alter table public.payment_events        enable row level security;
alter table public.subscription_history  enable row level security;
alter table public.payment_cancellations enable row level security;
revoke all on public.payment_events, public.subscription_history, public.payment_cancellations
    from anon, authenticated;

-- The month-wide usage sum on the admin overview.
create index voice_calls_started_idx on public.voice_calls (started_at);
