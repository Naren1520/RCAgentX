-- Plans, subscriptions and usage.
--
-- Everything a person is allowed to use is decided here, so it can be changed
-- from the admin app without a deploy: what each plan costs, how many laptops
-- it allows, and how much hosted voice time it includes. Like the core tables,
-- these are reached only by the Go services; the public keys have no access.

create table public.plans (
    id                       text primary key check (id ~ '^[a-z0-9][a-z0-9-]{1,31}$'),
    name                     text not null check (char_length(name) between 1 and 40),
    description              text not null default '' check (char_length(description) <= 200),
    -- Price per month in the currency's smallest unit (paise, cents).
    price_minor              integer not null default 0 check (price_minor >= 0),
    currency                 text not null default 'INR' check (currency ~ '^[A-Z]{3}$'),
    max_devices              integer not null check (max_devices between 1 and 1000),
    -- Hosted voice call time included each calendar month. 0 means none:
    -- the free in-browser voice mode still works.
    voice_minutes_per_month  integer not null check (voice_minutes_per_month between 0 and 100000),
    max_call_minutes         integer not null check (max_call_minutes between 1 and 240),
    -- Shown on the website. A plan that is not public can still be given to
    -- someone from the admin app.
    is_public                boolean not null default true,
    -- The plan of everyone without a subscription. Exactly one plan has it.
    is_default               boolean not null default false,
    sort_order               integer not null default 0,
    archived_at              timestamptz,
    created_at               timestamptz not null default now(),
    updated_at               timestamptz not null default now(),
    check (not (is_default and archived_at is not null))
);

create unique index plans_one_default_idx on public.plans ((true)) where is_default;

insert into public.plans (id, name, description, price_minor, currency, max_devices, voice_minutes_per_month, max_call_minutes, is_default, sort_order)
values
    ('free', 'Free', 'One laptop, with a little voice calling to try it.', 0, 'INR', 1, 10, 10, true, 0),
    ('pro', 'Pro', 'More laptops and enough voice calling for daily use.', 49900, 'INR', 5, 300, 60, false, 1);

-- One row per person who is on something other than the default plan.
create table public.subscriptions (
    user_id               uuid primary key references auth.users (id) on delete cascade,
    plan_id               text not null references public.plans (id),
    status                text not null default 'active' check (status in ('active', 'past_due', 'canceled')),
    current_period_start  timestamptz not null default now(),
    -- Null means it does not end by itself.
    current_period_end    timestamptz,
    -- Who put the person on this plan: an administrator, or a payment.
    source                text not null default 'admin' check (source in ('admin', 'payment')),
    provider_ref          text,
    created_at            timestamptz not null default now(),
    updated_at            timestamptz not null default now()
);

create index subscriptions_plan_id_idx on public.subscriptions (plan_id);

-- One row per hosted voice call. Time is counted from started_at to ended_at,
-- and never past max_seconds; a call whose end was never reported counts as
-- running until max_seconds, so a lost report cannot give away free time.
create table public.voice_calls (
    id           uuid primary key default gen_random_uuid(),
    user_id      uuid not null references auth.users (id) on delete cascade,
    device_id    uuid references public.devices (id) on delete set null,
    room         text not null unique,
    started_at   timestamptz not null default now(),
    max_seconds  integer not null check (max_seconds between 1 and 14400),
    ended_at     timestamptz
);

create index voice_calls_user_started_idx on public.voice_calls (user_id, started_at);

-- Seconds a call counts for, as of now.
create function public.voice_call_seconds(c public.voice_calls) returns integer
language sql stable
set search_path = ''
as $$
    select greatest(0, least(
        c.max_seconds,
        ceil(extract(epoch from (coalesce(c.ended_at, now()) - c.started_at)))::integer
    ));
$$;

-- Settings that apply to everyone, changed from the admin app.
create table public.app_settings (
    key         text primary key check (key ~ '^[a-z][a-z0-9_]{1,63}$'),
    value       jsonb not null,
    updated_at  timestamptz not null default now()
);

insert into public.app_settings (key, value) values
    -- Turns hosted voice calls off for everyone at once.
    ('voice_enabled', 'true'),
    -- What one minute of a hosted call costs you, in the smallest unit of
    -- cost_currency. Only used for the cost figures in the admin app.
    ('voice_cost_minor_per_minute', '0'),
    ('cost_currency', '"INR"');

alter table public.plans enable row level security;
alter table public.subscriptions enable row level security;
alter table public.voice_calls enable row level security;
alter table public.app_settings enable row level security;

revoke all on public.plans from anon, authenticated;
revoke all on public.subscriptions from anon, authenticated;
revoke all on public.voice_calls from anon, authenticated;
revoke all on public.app_settings from anon, authenticated;
revoke all on function public.voice_call_seconds(public.voice_calls) from public, anon, authenticated;
