# Going to production

What to set up outside the code before real users sign up.

## Hosting

The stack in this folder runs on one Linux server with Docker: the API, the relay, the website and, optionally, the voice worker, behind Caddy, which gets and renews TLS certificates by itself. The database and sign-in are a hosted Supabase project.

### 1. Supabase

Create a project at supabase.com. Then set the repository variables and secrets listed at the top of `.github/workflows/supabase.yml` and run that workflow: it applies the migrations in `supabase/migrations` and the sign-in and email settings from `supabase/config.toml`.

### 2. Domains and server

Point three names at the server (DNS A records), for example `app.`, `api.` and `relay.` on your domain. Open ports 80 and 443 (TCP) and 443 (UDP); nothing else needs to be public.

On the server:

```sh
sudo mkdir -p /opt/rcagentx && cd /opt/rcagentx
# copy deploy/.env.example here as .env and fill it in
chmod 600 .env
```

### 3. Deploys

Add the variables and secrets listed at the top of `.github/workflows/deploy.yml`. Every push to `main` then builds the images, pushes them to the GitHub container registry and updates the server. The `NEXT_PUBLIC_*` variables are compiled into the website, so changing one means running the workflow again.

For `DEPLOY_KNOWN_HOSTS`, run `ssh-keyscan your-server` and check the fingerprint against the server before saving it. The registry packages are private by default: on the server run `docker login ghcr.io` once with a token that can read packages.

To deploy by hand instead, copy `docker-compose.yml`, `Caddyfile` and `monitoring/` next to `.env` and run:

```sh
docker compose --env-file .env pull
docker compose --env-file .env up -d
```

Add `--profile voice` for voice calls and `--profile monitoring` for Prometheus. To go back to an earlier version, set `IMAGE_TAG` in `.env` to that commit's hash and run `up -d` again.

### 4. The laptop app

Pushing a version tag builds the app for Windows, macOS and Linux and publishes it as a GitHub release, with a checksum file:

```sh
git tag v1.0.0
git push origin v1.0.0
```

The workflow (`.github/workflows/release.yml`) compiles the API and relay addresses from the `NEXT_PUBLIC_API_URL` and `NEXT_PUBLIC_RELAY_URL` variables into the app, and refuses to build unless they are `https://` and `wss://`. The website's download page links to the latest release of this repository; set `NEXT_PUBLIC_DOWNLOAD_URL` if the builds live somewhere else. The repository's releases must be public for those links to work.

The builds are not code-signed, so Windows and macOS warn about an unknown publisher the first time the app is opened. Removing that warning needs a Windows code-signing certificate and an Apple Developer ID; add the signing steps to the release workflow once you have them.

On Windows the app installs for the current user into `%LOCALAPPDATA%\Programs\RCAgentX`, with no administrator rights. Its settings and log are in `%APPDATA%\rcagentx` (`~/Library/Application Support/rcagentx` on macOS, `~/.config/rcagentx` on Linux) and its access key is in the system's password vault. The log file never contains keys and is what to ask a user for when something goes wrong.

### Growing past one server

One server is enough to start. When it is not, every service can run as several copies behind a load balancer.

The API and the website keep no state. Run as many copies as you need. Nothing else changes.

The relay holds the open connections, so its copies must be able to pass messages to each other. They do that through one shared Redis server:

- A browser can be connected to one relay and its laptop to another. The message travels through Redis.
- Redis also holds the list of laptops that are online. Each relay renews its own entries every 15 seconds. If a relay dies, its laptops drop off the list within 45 seconds and reconnect to another relay.
- If a laptop reconnects and lands on a different relay, the old connection is closed. There is never more than one per laptop.
- The load balancer needs WebSocket support and nothing else. It does not need sticky sessions.

To turn it on:

1. Set `REDIS_PASSWORD` in `.env` to a long random value (`openssl rand -hex 32`).
2. Set `RELAY_BUS_URL=redis://:<that password>@redis:6379/0` in `.env`.
3. Start the stack with `--profile scale` added. This starts Redis next to the other services. It has no public port and stores nothing on disk.
4. Start more relays, for example `docker compose --env-file .env --profile scale up -d --scale relay=3`.

Every relay must have the same `RELAY_BUS_URL`. A relay with an empty `RELAY_BUS_URL` works alone and cannot see the others.

For relays on several servers, use one Redis that all of them can reach over a private network, or a hosted Redis. Use a `rediss://` address there so the connection is encrypted. Never open Redis to the internet. Treat `RELAY_BUS_URL` as a secret: it contains the password.

If Redis goes down:

- The relays keep running and reconnect by themselves. Do not restart them.
- A browser and a laptop on the same relay keep working.
- A browser and a laptop on different relays cannot reach each other until Redis is back. The browser shows the laptop as offline.
- Messages sent between relays during the outage are lost. Nothing is stored in Redis, so there is nothing to restore afterwards.

What to watch:

- `GET /healthz` on the relay shows `"bus": {"kind": "redis", "connected": true}`. It still answers 200 when Redis is down, so the relay is not restarted for it.
- `rcagentx_relay_bus_up` is 1 when the relay can reach Redis and 0 when it cannot.
- `rcagentx_relay_bus_failures_total` counts messages and presence updates that could not reach the other relays.

Limits to know about:

- The limit of 10 open tabs per account is counted on each relay, not across all of them.
- One Redis server carries all traffic between relays. That is enough for a long time. Past it, the next step is Redis Cluster or NATS; the relay's bus is a small interface (`apps/relay/internal/bus`) made to be swapped.

## Email

Account emails (confirm address, reset password, password changed) are sent by Supabase Auth through your own SMTP provider.

1. Pick a provider (Resend, Postmark, Amazon SES, SendGrid) and verify your sending domain with it: add the SPF and DKIM records it gives you. Without them mail goes to spam.
2. In `supabase/.env` set `SITE_URL` to the website's address, `SMTP_ENABLED=true`, and the provider's `SMTP_*` values. `SMTP_FROM` must be on the verified domain.
3. Apply it to the hosted project:

```sh
supabase link --project-ref <your-project-ref>
supabase config push
```

`email_sent` in `supabase/config.toml` caps emails per hour. Keep it at or below your provider's limit.

## Error reports

Create one Sentry project and put its DSN in:

- `SENTRY_DSN` for the API and relay (root `.env`) and for the voice worker (`apps/voice/.env`)
- `NEXT_PUBLIC_SENTRY_DSN` for the website (`apps/web/.env.local`)

Set `APP_ENV=production` (and `NEXT_PUBLIC_APP_ENV=production`) so reports are labelled. Every error-level log line from the API and relay becomes a report. Reports never include request bodies, cookies, headers or prompts. Turn on email or Slack alerts for new issues in Sentry's alert settings.

## Plans, limits and voice minutes

Plans (price, laptops, voice minutes a month, longest call), who is on which plan, and the switch and cost for hosted voice are all edited in the admin app; the API picks changes up within 30 seconds. Everyone without a subscription is on the plan marked as default. An administrator can also put an account on a plan by hand.

### Taking payments

People pay for a plan through Razorpay, monthly, until they stop renewing. To switch it on:

1. In the Razorpay dashboard, turn on Subscriptions (in test mode and in live mode) and create API keys.
2. Add a webhook pointing at `https://api.<your domain>/v1/billing/webhook`, type a long random secret, and tick every `subscription.*` event.
3. Put the key id, key secret and webhook secret in `deploy/.env` as `RAZORPAY_KEY_ID`, `RAZORPAY_KEY_SECRET` and `RAZORPAY_WEBHOOK_SECRET`, then restart the API. With any of them empty, paying stays switched off.

Prices come from the plans in the admin app. Changing a price applies to new subscribers; people already paying keep their price. When an administrator removes or replaces a paid subscription, the API tells Razorpay to stop charging within a minute. Refunds are made in the Razorpay dashboard.

Every payment gets an invoice, numbered in order within each financial year, which the person can print from their Plan and usage page. Before taking live payments, fill in "Invoices and tax" in the admin app's settings: business name, address, GSTIN, state, GST rate and service code. Plan prices include GST. With no GSTIN set, people get plain receipts with no tax lines. Invoices cannot be edited once issued, so check these details with your accountant first. Try everything with test keys first: Razorpay's test cards work, and "Charge this now" in its dashboard plays a renewal or a failed payment.

Voice minutes are counted from when a call starts until it ends. So that a call whose browser tab was simply closed stops counting, add a webhook in the LiveKit project settings pointing at `https://api.<your domain>/v1/voice/webhook`, signed with the same API key as `LIVEKIT_API_KEY`. Without it such a call counts up to its full allowed length.

## Metrics and alerts

Start the stack with `--profile monitoring` to run Prometheus with `monitoring/prometheus.yml`; it is reachable only from the server itself, on port 9090. `monitoring/alerts.yml` has the alert rules: a service down, server errors, slow requests, every laptop dropping at once, a relay copy losing Redis, and pairing-code guessing. Send them somewhere a person will see with Alertmanager.

The metrics ports must not be reachable from the internet.

## Legal pages

`/privacy` and `/terms` are built from `apps/web/src/features/legal`. The operator name, contact email and governing law are in `site.ts`. Have a lawyer review both pages before launch, and update the list of companies in the privacy policy whenever a provider changes.

## Automatic rollback

`.github/workflows/verify-deploy.yml` runs after every push to `main`. It waits for Render to put the new version live, then checks that the API, the relay and the website answer properly. If they do not, it puts the previous version back on Render and Netlify and fails, so you get GitHub's failure email.

It is skipped until the `SMOKE_API_URL` repository variable is set. Add these under Settings, Secrets and variables, Actions:

| Kind | Name | Value |
|---|---|---|
| Variable | `SMOKE_API_URL` | The API's address, without a trailing slash |
| Variable | `SMOKE_RELAY_URL` | The relay's `https://` address |
| Variable | `SMOKE_WEB_URL` | The website's address |
| Variable | `RENDER_API_SERVICE_ID`, `RENDER_RELAY_SERVICE_ID` | Each service's id, the `srv-...` part of its Render dashboard address |
| Variable | `NETLIFY_SITE_ID` | Site configuration, Site details, Site ID |
| Secret | `RENDER_API_KEY` | Render, Account settings, API keys |
| Secret | `NETLIFY_AUTH_TOKEN` | Netlify, User settings, Applications, Personal access tokens |

Without the Render or Netlify values it still checks and reports, but cannot roll back. After a rollback Render may switch automatic deploys off for that service: turn them back on in its settings once the fix is merged.

Apply new files in `supabase/migrations` before the code that needs them goes live. The Supabase workflow does this on a push to `main` when it is set up; otherwise run the new file in the Supabase SQL editor first.
