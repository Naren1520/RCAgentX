# Running the application

How to set up and start RCAgentX on your own machine. Commands are shown for Windows PowerShell; on macOS and Linux use `cp` for `Copy-Item` and forward slashes.

## Contents

1. [What you need](#1-what-you-need)
2. [What runs](#2-what-runs)
3. [First-time setup](#3-first-time-setup)
4. [Start and stop](#4-start-and-stop)
5. [Try it](#5-try-it)
6. [The laptop app](#6-the-laptop-app)
7. [Voice calls (optional)](#7-voice-calls-optional)
8. [Payments and invoices (optional)](#8-payments-and-invoices-optional)
9. [Support chat (optional)](#9-support-chat-optional)
10. [Tests and checks](#10-tests-and-checks)
11. [When something goes wrong](#11-when-something-goes-wrong)

## 1. What you need

| Tool | Used for | Check |
|---|---|---|
| Go 1.27 or newer | API, relay, laptop app | `go version` |
| Node.js 22 or newer and pnpm | Website | `node -v`, `pnpm -v` |
| Docker Desktop, running | Local database and sign-in | `docker info` |
| Supabase CLI | Starts the local database | `supabase --version` |
| Python 3.11 or newer | Voice calls only | `python --version` |

## 2. What runs

```mermaid
flowchart LR
    you["Your browser"] --> web["Website<br/>localhost:3000"]
    you --> api["API<br/>localhost:8080"]
    you --> relay["Relay<br/>localhost:8081"]
    app["Laptop app"] --> relay
    app --> api
    api --> db[("Supabase in Docker<br/>database 54322, sign-in 54321")]
    relay --> db
    you --> mail["Test inbox<br/>127.0.0.1:54324"]
    voice["Voice worker, optional"] --> lk["LiveKit in Docker, optional<br/>7880"]
    voice --> relay
```

| Service | Address | Started by |
|---|---|---|
| Website | http://localhost:3000 | `pnpm --dir apps/web dev` |
| API | http://localhost:8080 | `go run ./apps/api/cmd/api` |
| Relay | ws://localhost:8081 | `go run ./apps/relay/cmd/relay` |
| Database and sign-in | 127.0.0.1:54322 and :54321 | `supabase start` |
| Test inbox | http://127.0.0.1:54324 | `supabase start` |
| Voice server | ws://localhost:7880 | Docker, optional |
| Voice worker | none | `python main.py dev`, optional |

## 3. First-time setup

```mermaid
flowchart TD
    a["Install the tools in section 1"] --> b["Create the settings files"]
    b --> c["supabase start"]
    c --> d["Copy keys from 'supabase status' into the settings files"]
    d --> e["pnpm install for the website"]
    e --> f["Start the services"]
    f --> g["Create an account on the website"]
    g --> h["Confirm it from the test inbox"]
```

Run these from the `RCAgentX` folder.

Create the settings files. None of them is committed to git.

```powershell
Copy-Item supabase/.env.example supabase/.env
Copy-Item .env.example .env
Copy-Item apps/web/.env.example apps/web/.env.local
```

Start the database. The first time, this downloads several images and takes a few minutes. It also applies every file in `supabase/migrations`.

```powershell
supabase start
```

Show the local keys:

```powershell
supabase status
```

Fill in the settings files from that output.

| File | Setting | Value |
|---|---|---|
| `.env` | `DATABASE_URL` | The "DB URL" line |
| `.env` | `SUPABASE_URL` | The "API URL" line |
| `.env` | `SUPABASE_JWT_SECRET` | The "JWT secret" line |
| `.env` | `VOICE_GRANT_SECRET` | Any 32 or more random characters, only if you use voice |
| `apps/web/.env.local` | `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | The "Publishable key" line |

The other lines in the example files already hold the right local values. Leave the `RAZORPAY_`, `LIVEKIT_` and `SENTRY_` lines empty unless you need them.

Install the website's packages:

```powershell
pnpm --dir apps/web install
```

## 4. Start and stop

### With the scripts

If you have the outer folder that holds both `RCAgentX` and `RCAgentX-admin`, it contains two scripts that start and stop everything, the admin application included.

```powershell
..\start.bat
```

```powershell
..\stop.bat
```

`start.bat` starts the database if needed, opens each service in its own minimised window, waits until all of them answer and prints the addresses. It starts voice calling too when voice is set up (section 7). `stop.bat` stops the services and leaves the database running; `stop.bat all` stops the database and voice server as well. Local data is kept either way.

### By hand

Each command needs its own terminal, in this order.

```mermaid
flowchart LR
    s1["1. supabase start"] --> s2["2. API"]
    s1 --> s3["3. Relay"]
    s2 --> s4["4. Website"]
    s3 --> s4
    s4 --> s5["5. Laptop app, when you want to pair one"]
```

```powershell
go run ./apps/api/cmd/api
```

```powershell
go run ./apps/relay/cmd/relay
```

```powershell
pnpm --dir apps/web dev
```

Stop each with Ctrl+C. Stop the database with `supabase stop`; your data is kept.

Check they are up:

```powershell
curl.exe http://localhost:8080/healthz
```

```powershell
curl.exe http://localhost:8081/healthz
```

## 5. Try it

1. Open http://localhost:3000 and create an account.
2. Open the test inbox at http://127.0.0.1:54324 and follow the confirmation link. No real email is sent locally.
3. Sign in. The page lists your laptops, which is empty until you pair one.
4. Start the laptop app (next section), switch it on and confirm the code on the website.
5. Pick the laptop, pick an agent and send a prompt.

## 6. The laptop app

Build and start it. `RCAGENTX_SKIP_INSTALL=1` runs it from where it is instead of installing it into your user profile.

```powershell
go build -tags desktop,production -ldflags "-H windowsgui" -o bin/RCAgentX.exe ./apps/daemon/cmd/rcagentx-desktop
```

```powershell
$env:RCAGENTX_SKIP_INSTALL = "1"; .\bin\RCAgentX.exe
```

In its window choose the folder agents work in and how much they may do:

| Choice | What agents may do |
|---|---|
| Read only | Read and answer. Nothing is changed |
| Ask me first | Each command or file change is shown on your phone for you to allow or refuse |
| Allow changes | Edit files in the work folder without asking |

At least one agent program must be installed on the same machine and signed in. The laptop app finds them by the command each one installs.

| Agent | Command it looks for | Status |
|---|---|---|
| Claude Code | `claude` | Supported |
| Codex | `codex` | Experimental |
| Kiro | `kiro-cli` | Experimental |
| Gemini CLI | `gemini` | Experimental |
| Cursor CLI | `cursor-agent` | Experimental |
| GitHub Copilot CLI | `copilot` | Experimental |
| OpenCode | `opencode` | Experimental |
| Goose | `goose` | Experimental |
| Qwen Code | `qwen` | Experimental |
| Auggie | `auggie` | Experimental |
| Mistral Vibe | `vibe-acp` | Experimental |
| Junie | `junie` | Experimental |
| Droid | `droid` | Experimental |
| Cline | `cline` | Experimental |

Experimental means the agent was added from its documentation and tested against a stand-in, not yet against the real program. Editors such as Cursor, Kiro, Zed, Windsurf and Trae are not agents RCAgentX can drive; only their command-line tools are.

## 7. Voice calls (optional)

Without this, the Call button uses the free voice mode built into the browser. For hosted calls you need a Sarvam API key and a language model key: Gemini, a fallback provider such as Grok, or Claude (section 9 lists them).

```mermaid
flowchart LR
    k["Get Sarvam and language model keys"] --> e["Fill in the LIVEKIT_ lines and VOICE_GRANT_SECRET in .env"]
    e --> l["Start the LiveKit server in Docker"]
    l --> v["Create the Python environment"]
    v --> f["Fill in apps/voice/.env"]
    f --> r["Start the worker"]
```

In `.env` set `LIVEKIT_URL=ws://localhost:7880`, `LIVEKIT_API_KEY=devkey`, `LIVEKIT_API_SECRET=secret` (the fixed keys of LiveKit's development mode) and a `VOICE_GRANT_SECRET`, then restart the API and the relay.

Start the voice server:

```powershell
docker run -d --name rcagentx-livekit -p 7880:7880 -p 7881:7881 -p 7882:7882/udp livekit/livekit-server --dev --bind 0.0.0.0 --node-ip 127.0.0.1
```

Set up the worker once:

```powershell
cd apps/voice; python -m venv .venv; .venv\Scripts\pip install -r requirements.txt; Copy-Item .env.example .env
```

Put your Sarvam key, a language model key, the same LiveKit values and the same `VOICE_GRANT_SECRET` into `apps/voice/.env`. The worker also reads the `.env` at the top of the repository, so a line that is already there need not be repeated. Then start it:

```powershell
cd apps/voice; .venv\Scripts\python main.py dev
```

Once `apps/voice/.env` and `apps/voice/.venv` exist and `LIVEKIT_API_KEY` is set in `.env`, `start.bat` starts the voice server and the worker for you.

## 8. Payments and invoices (optional)

Paying for a plan is switched off until three settings are filled in. Use Razorpay's test keys locally, never the live ones.

| Setting in `.env` | From |
|---|---|
| `RAZORPAY_KEY_ID`, `RAZORPAY_KEY_SECRET` | Razorpay dashboard, test mode, API keys |
| `RAZORPAY_WEBHOOK_SECRET` | The secret you type when adding the webhook |

Razorpay cannot reach `localhost`, so renewals and cancellations made on Razorpay's side only arrive if you expose the API through a tunnel and point the webhook at `<tunnel address>/v1/billing/webhook`. The first payment works without that, because the website confirms it directly.

Invoices are issued for every payment. Who the seller is and what tax applies are set in the admin application under "Invoices and tax". With no GSTIN set, people get plain receipts.

## 9. Support chat (optional)

The Contact page has an assistant that answers questions about the product. It is switched off, and the page shows only its contact form, until the API has a language model key. The voice assistant uses the same keys.

Gemini is asked first. If it fails, is out of quota or answers in the wrong shape, the fallback provider is asked, then Claude. Only the providers that have a key are used.

| Setting in `.env` | Meaning |
|---|---|
| `GEMINI_API_KEY` | A key from Google AI Studio (https://aistudio.google.com/apikey) |
| `GEMINI_MODEL` | Which Gemini model answers. Empty means `gemini-flash-lite-latest` |
| `FALLBACK_LLM_API_KEY` | A key for the fallback provider. The default provider is xAI's Grok (https://console.x.ai) |
| `FALLBACK_LLM_BASE_URL` | The fallback's chat-completions address. Empty means `https://api.x.ai/v1`. Must be `https://` |
| `FALLBACK_LLM_MODEL` | The fallback's model. Empty means `grok-4.7` |
| `ANTHROPIC_API_KEY` | A key from the Claude Console (optional, asked last) |
| `SUPPORT_MODEL` | Which Claude model answers. Empty means `claude-opus-5-6` |
| `SUPPORT_DAILY_ANSWERS` | The most answers written in 24 hours across all visitors. Default 1000 |

With all three keys empty the chat is off. On Gemini's free tier Google may use what is sent to improve its products; use a paid key before real visitors use the chat.

Restart the API after changing these. What the assistant knows is the file `apps/api/internal/support/knowledge.md`; edit it when the product changes. Chats are read and deleted in the admin application under "Support chats".

## 10. Tests and checks

| What | Command, from the `RCAgentX` folder |
|---|---|
| Go formatting | `gofmt -l apps packages` (prints nothing when clean) |
| Go checks | `go vet ./...` |
| Go tests | `go test ./...` |
| Go tests that need Postgres | `go test -p 1 -run Integration ./apps/... ./packages/...` with `TEST_DATABASE_URL` set (see below) |
| Website types | `pnpm --dir apps/web exec tsc --noEmit` |
| Website lint | `pnpm --dir apps/web lint` |
| Website tests | `pnpm --dir apps/web test` |
| Website build | `pnpm --dir apps/web build` |
| Voice worker tests | `cd apps/voice; .venv\Scripts\python -m unittest discover -s tests` |

The tests whose names start with `TestIntegration` use a real Postgres: the idempotency store, the job queue and the paged lists. They skip themselves unless `TEST_DATABASE_URL` names a database with the migrations applied. Use a throwaway database, never one with real data, because the tests add and remove rows. With the local Supabase stack running:

```powershell
docker exec supabase_db_RCAgentX psql -U postgres -c "create database rcagentx_test"
Get-Content supabase/tests/stub_auth.sql | docker exec -i supabase_db_RCAgentX psql -U postgres -d rcagentx_test -q
Get-ChildItem supabase/migrations/*.sql | Sort-Object Name | ForEach-Object { Get-Content $_ | docker exec -i supabase_db_RCAgentX psql -U postgres -d rcagentx_test -q -v ON_ERROR_STOP=1 }
$env:TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:54322/rcagentx_test?sslmode=disable"
go test -p 1 -count=1 -run Integration ./apps/... ./packages/...
```

CI runs the same tests against a fresh Postgres on every push.

After adding a file to `supabase/migrations`, apply it:

```powershell
supabase migration up
```

## 11. When something goes wrong

```mermaid
flowchart TD
    p["Something does not work"] --> q1{"Does the website open"}
    q1 -->|"no"| a1["Is 'pnpm dev' running, is port 3000 free"]
    q1 -->|"yes"| q2{"Can you sign in"}
    q2 -->|"no"| a2["Is Docker running, did 'supabase start' finish,<br/>is the publishable key in apps/web/.env.local"]
    q2 -->|"yes"| q3{"Do your laptops load"}
    q3 -->|"no"| a3["Is the API running, does /healthz answer,<br/>is SUPABASE_JWT_SECRET right in .env"]
    q3 -->|"yes"| q4{"Is the laptop shown as online"}
    q4 -->|"no"| a4["Is the relay running, is the laptop app switched on"]
    q4 -->|"yes"| a5["Is an agent installed and signed in on the laptop"]
```

| Symptom | Likely cause | Fix |
|---|---|---|
| `supabase start` fails | Docker is not running | Open Docker Desktop and wait until it is ready |
| A service says the address is already in use | An earlier copy is still running | Run `stop.bat`, or close that terminal |
| Sign-up email never arrives | Local emails go to the test inbox | Open http://127.0.0.1:54324 |
| API exits at start with a message about a setting | A required line in `.env` is empty | Fill it in; the message names it |
| "You need to sign in again" straight after signing in | `SUPABASE_JWT_SECRET` does not match | Copy it again from `supabase status` |
| Laptop app says it was removed from your account | It was removed on the website | Switch it on again and pair it |
| Pairing refused: laptop limit | The plan allows fewer laptops | Remove one, or change plan |
| Call button uses the browser voice | Hosted voice is not set up, switched off, or minutes are used up | See section 7 and the Plan and usage page |
| "Get Pro" button is missing | Razorpay settings are empty | See section 8 |
| Contact page shows only the form, no assistant | `ANTHROPIC_API_KEY` is empty, or the API was not restarted | See section 9 |
| Agent not listed | Its program is not installed on the laptop | Install it, sign in to it, reload |

Each service logs to its own terminal or window. Every error shown on the website includes a request id that also appears in the API's log line for that request.
