# Data model

The database is Postgres, hosted by Supabase. Accounts live in Supabase's own `auth.users` table; everything else is in the `public` schema and is created by the files in `supabase/migrations`, applied in order.

Prompts, agent replies and code are not in the database. They are kept on the owner's laptop.

## Contents

1. [Entity relationship diagram](#1-entity-relationship-diagram)
2. [Tables by area](#2-tables-by-area)
3. [Table reference](#3-table-reference)
4. [Record lifecycles](#4-record-lifecycles)
5. [Rules the database enforces](#5-rules-the-database-enforces)
6. [Access](#6-access)
7. [What happens when an account is deleted](#7-what-happens-when-an-account-is-deleted)
8. [Migrations](#8-migrations)

## 1. Entity relationship diagram

```mermaid
erDiagram
    AUTH_USERS ||--o{ DEVICES : "pairs"
    AUTH_USERS ||--o{ PAIRING_REQUESTS : "claims"
    DEVICES |o--o{ PAIRING_REQUESTS : "created by"
    AUTH_USERS ||--o| SUBSCRIPTIONS : "has at most one"
    PLANS ||--o{ SUBSCRIPTIONS : "chosen in"
    AUTH_USERS ||--o{ VOICE_CALLS : "makes"
    DEVICES |o--o{ VOICE_CALLS : "talks to"
    AUTH_USERS ||--o| BILLING_PROFILES : "has at most one"
    AUTH_USERS |o--o{ INVOICES : "billed to"
    AUTH_USERS ||--o{ SUBSCRIPTION_HISTORY : "has"
    AUTH_USERS |o--o{ PAYMENT_EVENTS : "about"

    AUTH_USERS {
        uuid id PK
        text email
    }
    DEVICES {
        uuid id PK
        uuid user_id FK
        text name
        text platform
        bytea token_hash UK
        timestamptz created_at
        timestamptz last_seen_at
        timestamptz revoked_at
    }
    PAIRING_REQUESTS {
        uuid id PK
        text code UK
        bytea poll_hash UK
        text device_name
        text platform
        text status
        uuid user_id FK
        uuid device_id FK
        timestamptz expires_at
    }
    PLANS {
        text id PK
        text name
        int price_minor
        text currency
        int max_devices
        int voice_minutes_per_month
        int max_call_minutes
        boolean is_public
        boolean is_default
        timestamptz archived_at
        text razorpay_plan_id
    }
    SUBSCRIPTIONS {
        uuid user_id PK
        text plan_id FK
        text status
        timestamptz current_period_start
        timestamptz current_period_end
        text source
        text provider_ref UK
        boolean cancel_at_period_end
        int price_minor
        text currency
    }
    VOICE_CALLS {
        uuid id PK
        uuid user_id FK
        uuid device_id FK
        text room UK
        timestamptz started_at
        int max_seconds
        timestamptz ended_at
    }
    BILLING_PROFILES {
        uuid user_id PK
        text name
        text address
        text state_code
        text gstin
    }
    INVOICES {
        uuid id PK
        text number UK
        uuid user_id FK
        text payment_id UK
        text kind
        text currency
        int total_minor
        int taxable_minor
        int cgst_minor
        int sgst_minor
        int igst_minor
        numeric gst_rate_percent
        jsonb seller
        jsonb buyer
        timestamptz paid_at
        timestamptz issued_at
    }
    INVOICE_COUNTERS {
        text series PK
        int last
    }
    SUBSCRIPTION_HISTORY {
        bigint id PK
        uuid user_id FK
        text plan_id
        text status
        text source
        text note
        timestamptz at
    }
    PAYMENT_EVENTS {
        text id PK
        text event
        text provider_ref
        uuid user_id FK
        timestamptz received_at
    }
    PAYMENT_CANCELLATIONS {
        text provider_ref PK
        timestamptz requested_at
        timestamptz done_at
        int attempts
        text last_error
    }
    APP_SETTINGS {
        text key PK
        jsonb value
        timestamptz updated_at
    }
```

`invoice_counters`, `payment_cancellations` and `app_settings` stand alone: they are joined by value, not by foreign key.

## 2. Tables by area

```mermaid
flowchart LR
    subgraph identity["Identity, owned by Supabase"]
        u["auth.users"]
    end
    subgraph laptops["Laptops"]
        d["devices"]
        p["pairing_requests"]
    end
    subgraph plans["Plans and usage"]
        pl["plans"]
        s["subscriptions"]
        v["voice_calls"]
        st["app_settings"]
    end
    subgraph money["Payments and invoices"]
        pe["payment_events"]
        pc["payment_cancellations"]
        sh["subscription_history"]
        bp["billing_profiles"]
        inv["invoices"]
        ic["invoice_counters"]
    end
    u --> d
    u --> p
    u --> s
    u --> v
    u --> bp
    u --> inv
    pl --> s
```

## 3. Table reference

### devices

One paired laptop.

| Column | Meaning |
|---|---|
| `user_id` | The account it belongs to |
| `name`, `platform` | Shown in the list; platform is `windows`, `darwin` or `linux` |
| `token_hash` | Hash of the laptop's secret token. The token itself is never stored |
| `last_seen_at` | Last time it connected |
| `revoked_at` | Set when the person removes it; it loses access at once |

### pairing_requests

A pairing in progress, modelled on the OAuth 2.0 device authorization grant (RFC 8628). Valid for 10 minutes.

| Column | Meaning |
|---|---|
| `code` | The short code the person types on the website |
| `poll_hash` | Hash of the secret the laptop polls with |
| `status` | `pending`, `claimed`, `consumed` |
| `user_id`, `device_id` | Filled in when the code is claimed |

### plans

What can be bought. Edited in the admin app.

| Column | Meaning |
|---|---|
| `price_minor`, `currency` | Monthly price in the smallest unit, including tax |
| `max_devices` | How many laptops |
| `voice_minutes_per_month`, `max_call_minutes` | Hosted voice allowance and the longest single call |
| `is_default` | The plan of every account with no active subscription. Exactly one |
| `is_public` | Whether it shows in the price list |
| `archived_at` | Withdrawn from sale |
| `razorpay_plan_*` | The matching plan at Razorpay and the price it charges |

### subscriptions

At most one row per account: the plan it is on.

| Column | Meaning |
|---|---|
| `status` | `active`, `past_due`, `canceled` |
| `current_period_end` | When the paid or granted period ends. Empty means no end |
| `source` | `payment` when the person pays, `admin` when staff set it |
| `provider_ref` | Razorpay's subscription id |
| `cancel_at_period_end` | The person asked to stop renewing |
| `price_minor`, `currency` | What this subscription charges, fixed when it started |

### voice_calls

One hosted voice call. Minutes used in a month are summed from these rows.

| Column | Meaning |
|---|---|
| `room` | The LiveKit room |
| `max_seconds` | The most this call may count for |
| `ended_at` | Empty while the call is open |

### app_settings

Switches and values that apply to everyone, edited in the admin app. The set of keys is fixed by the migrations.

| Key | Meaning |
|---|---|
| `voice_enabled` | Hosted voice on or off for everyone |
| `voice_cost_minor_per_minute`, `cost_currency` | Used for cost figures in the admin app |
| `invoice_seller_name`, `invoice_seller_address`, `invoice_seller_gstin`, `invoice_seller_state` | The business printed on invoices |
| `invoice_gst_rate_percent`, `invoice_sac`, `invoice_prefix` | Tax rate, service code and number prefix |

### billing_profiles

What a person wants printed on their invoices. Every field is optional.

### invoices

One row per payment. Never changed after it is written.

| Column | Meaning |
|---|---|
| `number` | For example `RC/2627/00001`: prefix, financial year, sequence |
| `payment_id` | Razorpay's payment id. Unique, so a payment is invoiced once |
| `kind` | `tax_invoice`, or `receipt` when the seller has no GST registration |
| `total_minor` | What was paid |
| `taxable_minor`, `cgst_minor`, `sgst_minor`, `igst_minor` | The price before tax and the tax. They always add up to the total |
| `seller`, `buyer` | Copies of the details as they were when the invoice was issued |

### invoice_counters

The last number used in each series (prefix and financial year). Locked while a number is taken, so numbers have no gaps.

### payment_events

Every Razorpay webhook event handled, by Razorpay's own event id. Makes a repeated event harmless.

### subscription_history

An append-only record of what each account was on and why it changed.

### payment_cancellations

Subscriptions that must be cancelled at Razorpay because they were replaced or removed. The API works through this list every minute.

## 4. Record lifecycles

Pairing request:

```mermaid
stateDiagram-v2
    [*] --> pending: laptop asks for a code
    pending --> claimed: person types the code on the website
    claimed --> consumed: laptop collects its token
    pending --> [*]: expires after 10 minutes
    consumed --> [*]
```

Subscription paid through Razorpay:

```mermaid
stateDiagram-v2
    [*] --> NoRow: account created
    NoRow --> Active: first payment confirmed
    Active --> Active: renewal charged, period moves on
    Active --> Stopping: person stops renewing
    Stopping --> Canceled: paid period ends
    Active --> Canceled: renewals keep failing
    Active --> Replaced: staff set another plan
    Canceled --> Active: person pays again
    Replaced --> [*]
    NoRow: no row, default plan applies
    Stopping: active, cancel_at_period_end is true
    Replaced: source becomes admin, Razorpay told to stop
```

Device:

```mermaid
stateDiagram-v2
    [*] --> Paired: pairing consumed
    Paired --> Paired: connects, last_seen_at updated
    Paired --> Revoked: person or staff removes it
    Revoked --> [*]: deleted with the account
```

## 5. Rules the database enforces

| Rule | How |
|---|---|
| One default plan | Partial unique index on `plans` where `is_default` |
| A default plan cannot be archived | Check constraint |
| One subscription per account | `user_id` is the primary key |
| One Razorpay subscription belongs to one account | Partial unique index on `provider_ref` |
| One invoice per payment | Unique `payment_id` |
| Invoice parts add up | Check: total = taxable + CGST + SGST + IGST |
| Invoice number fits GST rules | Check: at most 16 characters; unique |
| A call cannot count for more than allowed | `voice_call_seconds` caps at `max_seconds` |
| Values are well formed | Checks on currency codes, plan ids, platform, state code and GSTIN shape |

## 6. Access

Row level security is switched on for every table, with no policies, and all rights are removed from the `anon` and `authenticated` roles. The browser therefore cannot read or write any table directly, even with a valid sign-in token. Only the services can.

```mermaid
flowchart LR
    browser["Browser"] -. "no direct access" .-> db[("Postgres")]
    api["api<br/>service connection"] --> db
    relay["relay<br/>service connection, reads devices"] --> db
    admin["admin api<br/>role rcagentx_admin<br/>explicit grants and policies only"] --> db
```

The admin application connects as its own role, which can do only what it has been granted table by table. It can read invoices but not change them, and can change a setting's value but not add or remove a setting.

## 7. What happens when an account is deleted

| Table | Effect |
|---|---|
| `devices`, `pairing_requests`, `subscriptions`, `voice_calls`, `billing_profiles`, `subscription_history` | Deleted with the account |
| `invoices` | Kept, with `user_id` cleared. Tax records must be retained |
| `payment_events` | Kept, with `user_id` cleared |

## 8. Migrations

| File | Adds |
|---|---|
| `20261229000001_init.sql` | `devices`, `pairing_requests` |
| `20261230000001_billing.sql` | `plans`, `subscriptions`, `voice_calls`, `app_settings` |
| `20261230000002_payments.sql` | Razorpay columns, `payment_events`, `subscription_history`, `payment_cancellations` |
| `20261230000003_invoices.sql` | Invoice settings, `billing_profiles`, `invoice_counters`, `invoices` |
| `20261230000004_support.sql` | `support_chats`, `support_chat_tokens`, `support_messages` |

Apply them locally with `supabase migration up`. A migration that has been applied is never edited; a change is a new file.
