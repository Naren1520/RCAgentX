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

The API and the website keep no state and can run as many copies as needed behind a load balancer. The relay keeps live connections in memory, so it must stay a single copy until it is given a shared message bus; that is the first thing to build before adding relay servers.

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

## Metrics and alerts

Start the stack with `--profile monitoring` to run Prometheus with `monitoring/prometheus.yml`; it is reachable only from the server itself, on port 9090. `monitoring/alerts.yml` has the alert rules: a service down, server errors, slow requests, every laptop dropping at once, and pairing-code guessing. Send them somewhere a person will see with Alertmanager.

The metrics ports must not be reachable from the internet.

## Legal pages

`/privacy` and `/terms` are built from `apps/web/src/features/legal`. The operator name, contact email and governing law are in `site.ts`. Have a lawyer review both pages before launch, and update the list of companies in the privacy policy whenever a provider changes.
