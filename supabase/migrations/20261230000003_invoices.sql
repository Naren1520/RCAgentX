-- Invoices for payments, with GST.
--
-- Who the seller is and what tax applies are settings, edited in the admin
-- app. An invoice copies those details and the buyer's when it is issued and
-- is never changed afterwards: it is a tax record.

insert into public.app_settings (key, value) values
    -- The business that issues invoices, as it should appear on them.
    ('invoice_seller_name', '""'),
    ('invoice_seller_address', '""'),
    -- GST registration number. Empty means not registered: invoices are then
    -- plain receipts with no tax lines.
    ('invoice_seller_gstin', '""'),
    -- The seller's state, as the two-digit GST state code (29 is Karnataka).
    ('invoice_seller_state', '""'),
    -- GST charged, in percent. Plan prices include it.
    ('invoice_gst_rate_percent', '18'),
    -- The service accounting code printed on tax invoices.
    ('invoice_sac', '""'),
    -- Starts every invoice number: PREFIX/2627/00001.
    ('invoice_prefix', '"RC"')
on conflict (key) do nothing;

-- What a person wants on their invoices. All of it is optional.
create table public.billing_profiles (
    user_id    uuid primary key references auth.users (id) on delete cascade,
    name       text not null default '' check (char_length(name) <= 120),
    address    text not null default '' check (char_length(address) <= 400),
    state_code text not null default '' check (state_code ~ '^([0-9]{2})?$'),
    gstin      text not null default '' check (gstin ~ '^([0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z])?$'),
    updated_at timestamptz not null default now()
);

-- Invoice numbers run without gaps within a series (prefix and financial
-- year), as GST rules require. The row lock makes them strictly sequential.
create table public.invoice_counters (
    series text primary key,
    last   integer not null default 0 check (last >= 0)
);

create table public.invoices (
    id            uuid primary key default gen_random_uuid(),
    number        text not null unique check (char_length(number) <= 16),
    -- Kept when the account is deleted: tax records must be retained.
    user_id       uuid references auth.users (id) on delete set null,
    -- One invoice per payment, however often Razorpay tells us about it.
    payment_id    text not null unique,
    provider_ref  text,
    kind          text not null check (kind in ('tax_invoice', 'receipt')),
    plan_id       text,
    description   text not null,
    period_start  timestamptz,
    period_end    timestamptz,
    currency      text not null check (currency ~ '^[A-Z]{3}$'),
    total_minor   integer not null check (total_minor >= 0),
    taxable_minor integer not null check (taxable_minor >= 0),
    cgst_minor    integer not null default 0 check (cgst_minor >= 0),
    sgst_minor    integer not null default 0 check (sgst_minor >= 0),
    igst_minor    integer not null default 0 check (igst_minor >= 0),
    gst_rate_percent numeric(5, 2) not null default 0 check (gst_rate_percent between 0 and 100),
    sac           text not null default '',
    seller        jsonb not null,   -- name, address, gstin, state_code
    buyer         jsonb not null,   -- name, email, address, state_code, gstin
    paid_at       timestamptz not null,
    issued_at     timestamptz not null default now(),
    check (total_minor = taxable_minor + cgst_minor + sgst_minor + igst_minor)
);
create index invoices_user_idx on public.invoices (user_id, issued_at desc);
create index invoices_issued_idx on public.invoices (issued_at desc);

alter table public.billing_profiles enable row level security;
alter table public.invoice_counters enable row level security;
alter table public.invoices enable row level security;

revoke all on public.billing_profiles from anon, authenticated;
revoke all on public.invoice_counters from anon, authenticated;
revoke all on public.invoices from anon, authenticated;
