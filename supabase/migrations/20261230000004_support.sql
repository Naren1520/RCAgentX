-- Support chat on the Contact page.
--
-- A visitor gives a name and an email, then asks an assistant about the
-- product. Nobody is signed in, so a chat is opened with a random secret the
-- visitor's browser keeps; only its hash is stored, as with device tokens.
-- An email address alone never opens a chat: anyone can type anyone's.
--
-- Only the API reads and writes these tables. Row level security is on with
-- no policy for anon or authenticated, so the Supabase client libraries in
-- the browser can never reach them.

create table public.support_chats (
    id              uuid primary key default gen_random_uuid(),
    name            text not null check (char_length(name) between 1 and 80),
    -- Stored in lower case so one address is one visitor.
    email           text not null check (char_length(email) between 3 and 254 and email = lower(email)),
    -- Set when the visitor was signed in with this same address.
    user_id         uuid references auth.users (id) on delete set null,
    messages        integer not null default 0 check (messages >= 0),
    -- Held while an answer is being written, so one chat has one at a time.
    replying_until  timestamptz,
    created_at      timestamptz not null default now(),
    last_message_at timestamptz not null default now()
);
create index support_chats_email_idx on public.support_chats (email, created_at desc);
create index support_chats_recent_idx on public.support_chats (last_message_at desc);
create index support_chats_user_idx on public.support_chats (user_id) where user_id is not null;

-- A chat can be open in more than one browser, so it can have several keys.
create table public.support_chat_tokens (
    token_hash bytea primary key check (octet_length(token_hash) = 32),
    chat_id    uuid not null references public.support_chats (id) on delete cascade,
    created_at timestamptz not null default now()
);
create index support_chat_tokens_chat_idx on public.support_chat_tokens (chat_id, created_at);

create table public.support_messages (
    id         bigint generated always as identity primary key,
    chat_id    uuid not null references public.support_chats (id) on delete cascade,
    role       text not null check (role in ('visitor', 'assistant')),
    body       text not null check (char_length(body) between 1 and 4000),
    -- True when the assistant could not help and pointed to the contact form.
    show_form  boolean not null default false,
    created_at timestamptz not null default now()
);
create index support_messages_chat_idx on public.support_messages (chat_id, id);
-- For the daily cap on answers.
create index support_messages_recent_idx on public.support_messages (created_at) where role = 'assistant';

alter table public.support_chats enable row level security;
alter table public.support_chat_tokens enable row level security;
alter table public.support_messages enable row level security;

revoke all on public.support_chats from anon, authenticated;
revoke all on public.support_chat_tokens from anon, authenticated;
revoke all on public.support_messages from anon, authenticated;
