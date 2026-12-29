-- RCAgentX core schema.
--
-- Accounts live in Supabase Auth (auth.users). These tables are reached only
-- by the Go services over a direct Postgres connection. Row level security is
-- enabled with no policies, and the PostgREST roles are stripped of grants, so
-- nothing here is reachable with the public (anon/publishable) key.

create extension if not exists pgcrypto;

-- A paired laptop. The device token is shown to the daemon once and only its
-- SHA-256 hash is stored, so a database leak does not leak working tokens.
create table public.devices (
    id            uuid primary key default gen_random_uuid(),
    user_id       uuid not null references auth.users (id) on delete cascade,
    name          text not null check (char_length(name) between 1 and 64),
    platform      text not null check (platform in ('windows', 'darwin', 'linux')),
    token_hash    bytea not null unique,
    created_at    timestamptz not null default now(),
    last_seen_at  timestamptz,
    revoked_at    timestamptz
);

create index devices_user_id_idx on public.devices (user_id) where revoked_at is null;

-- Device pairing, modelled on the OAuth 2.0 device authorization grant
-- (RFC 8628): the daemon asks for a code, the signed-in user types the code
-- into the website, and the daemon collects its token by polling.
create table public.pairing_requests (
    id           uuid primary key default gen_random_uuid(),
    code         text not null unique,
    poll_hash    bytea not null unique,
    device_name  text not null check (char_length(device_name) between 1 and 64),
    platform     text not null check (platform in ('windows', 'darwin', 'linux')),
    status       text not null default 'pending'
                 check (status in ('pending', 'claimed', 'consumed')),
    user_id      uuid references auth.users (id) on delete cascade,
    device_id    uuid references public.devices (id) on delete set null,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null
);

create index pairing_requests_expires_at_idx on public.pairing_requests (expires_at);

alter table public.devices enable row level security;
alter table public.pairing_requests enable row level security;

revoke all on public.devices from anon, authenticated;
revoke all on public.pairing_requests from anon, authenticated;
