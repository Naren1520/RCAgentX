-- Reliability: idempotency keys and the background job queue.
--
-- Only the API reads and writes these tables. Row level security is on with
-- no policy for anon or authenticated, so the Supabase client libraries in
-- the browser can never reach them.

-- A request that changes something may carry an Idempotency-Key header. The
-- first request with a key does the work and its answer is stored here; a
-- repeat with the same key gets that answer back and the work is not done
-- twice. Keys belong to one caller (scope is the account id) and are deleted
-- after 24 hours.
create table public.idempotency_keys (
    scope        text not null check (char_length(scope) between 1 and 100),
    key          text not null check (char_length(key) between 8 and 128),
    -- A hash of the method, path and body, so a key cannot be reused for a
    -- different request.
    fingerprint  text not null check (char_length(fingerprint) = 64),
    -- Null while the first request is still being handled.
    status       integer check (status between 100 and 599),
    content_type text not null default '',
    body         bytea check (body is null or octet_length(body) <= 262144),
    created_at   timestamptz not null default now(),
    primary key (scope, key)
);
create index idempotency_keys_created_idx on public.idempotency_keys (created_at);

alter table public.idempotency_keys enable row level security;
revoke all on public.idempotency_keys from anon, authenticated;

-- Work that should not hold up a request, such as issuing an invoice after a
-- payment. A job is taken by one worker at a time, retried with a growing
-- wait when it fails, and kept as 'dead' after its last attempt so a person
-- can look at it.
create table public.jobs (
    id           uuid primary key default gen_random_uuid(),
    kind         text not null check (char_length(kind) between 1 and 80),
    payload      jsonb not null default '{}'::jsonb,
    -- Adding the same work twice does nothing while the first job exists.
    dedupe_key   text check (dedupe_key is null or char_length(dedupe_key) between 1 and 200),
    status       text not null default 'queued' check (status in ('queued', 'running', 'done', 'dead')),
    run_at       timestamptz not null default now(),
    attempts     integer not null default 0 check (attempts >= 0),
    max_attempts integer not null default 8 check (max_attempts between 1 and 100),
    -- Set while a worker has the job; a lock older than five minutes means
    -- the worker stopped, and the job is taken again.
    locked_at    timestamptz,
    last_error   text not null default '' check (char_length(last_error) <= 500),
    created_at   timestamptz not null default now(),
    finished_at  timestamptz,
    unique (kind, dedupe_key)
);
-- What workers look for: due jobs, oldest first.
create index jobs_due_idx on public.jobs (run_at) where status in ('queued', 'running');
create index jobs_finished_idx on public.jobs (finished_at) where status = 'done';

alter table public.jobs enable row level security;
revoke all on public.jobs from anon, authenticated;
