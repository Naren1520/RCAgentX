-- For integration tests on a plain Postgres only. Never run this against a
-- Supabase project: Supabase already provides all of it.
--
-- The migrations refer to Supabase's roles and its auth.users table. This
-- creates the smallest stand-ins so they apply to an empty database.
do $$
begin
    if not exists (select 1 from pg_roles where rolname = 'anon') then
        create role anon nologin;
    end if;
    if not exists (select 1 from pg_roles where rolname = 'authenticated') then
        create role authenticated nologin;
    end if;
end
$$;

create schema if not exists auth;
create table if not exists auth.users (
    id         uuid primary key default gen_random_uuid(),
    email      text,
    created_at timestamptz not null default now()
);
