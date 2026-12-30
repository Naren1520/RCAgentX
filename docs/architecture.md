# System architecture

RCAgentX lets a person reach the coding agents running on their own laptop from a phone. The laptop keeps one outbound connection open to a relay; the phone's browser connects to the same relay; the relay passes messages between the two. Nothing on the laptop is ever opened to the internet.

## Contents

1. [System context](#1-system-context)
2. [Containers](#2-containers)
3. [Responsibilities](#3-responsibilities)
4. [Code layout](#4-code-layout)
5. [Inside the laptop app](#5-inside-the-laptop-app)
6. [Inside the relay](#6-inside-the-relay)
7. [Scaling](#7-scaling)
8. [Security model](#8-security-model)
9. [Observability](#9-observability)
10. [Key decisions](#10-key-decisions)

## 1. System context

Who and what the system talks to.

```mermaid
flowchart LR
    person["Person<br/>phone or any browser"]
    admin["Staff member<br/>admin app, separate repository"]

    subgraph system["RCAgentX"]
        cloud["Hosted services<br/>website, API, relay, voice"]
        laptop["Laptop app<br/>on the person's own machine"]
    end

    agents["Coding agents on the laptop<br/>Claude Code, Codex, Kiro and others"]
    supabase["Supabase<br/>sign-in and Postgres"]
    razorpay["Razorpay<br/>payments"]
    livekit["LiveKit<br/>call audio"]
    sarvam["Sarvam AI<br/>speech to text, text to speech"]
    anthropic["Google Gemini, with a fallback provider<br/>voice and support assistant model"]

    person -->|"HTTPS, WebSocket"| cloud
    laptop -->|"outbound WebSocket"| cloud
    laptop -->|"starts and controls"| agents
    cloud --> supabase
    cloud --> razorpay
    cloud --> livekit
    cloud --> sarvam
    cloud --> anthropic
    admin -->|"own API, same database"| supabase
```

## 2. Containers

Each box is something that runs on its own.

```mermaid
flowchart TB
    browser["Browser<br/>Next.js website"]

    subgraph hosted["Hosted, stateless, any number of copies"]
        web["web<br/>Next.js server"]
        api["api<br/>Go, REST"]
        relay["relay<br/>Go, WebSocket"]
        voice["voice<br/>Python, LiveKit Agents"]
        bus[("Redis<br/>only when more than one relay")]
    end

    subgraph data["Managed"]
        auth["Supabase Auth"]
        db[("Postgres")]
    end

    subgraph laptop["Person's laptop"]
        daemon["Laptop app<br/>Go, Wails window and tray"]
        store[("Session files<br/>local disk")]
        vault[("OS password vault<br/>device token")]
        agent["Agent programs"]
    end

    browser -->|"pages"| web
    browser -->|"REST with sign-in token"| api
    browser -->|"WebSocket /ws/browser"| relay
    browser -->|"sign in"| auth
    daemon -->|"WebSocket /ws/device"| relay
    daemon -->|"pairing"| api
    daemon --> store
    daemon --> vault
    daemon -->|"child process"| agent
    api --> db
    relay --> db
    relay <--> bus
    voice -->|"WebSocket, limited grant"| relay
    voice -->|"audio"| browser
```

## 3. Responsibilities

| Part | Owns | Does not do |
|---|---|---|
| Website (`apps/web`) | Every screen the person sees: sign-in, laptops, sessions, approvals, plan, invoices | Holds no secrets; talks only to Supabase Auth, the API, the relay and LiveKit |
| API (`apps/api`) | Pairing, the list of laptops, plans and limits, voice call start and metering, payments, invoices | Never sees prompts, agent output or code |
| Relay (`apps/relay`) | Carrying messages between a person's browser and their own laptop; presence | Stores nothing; cannot read meaning into what it carries beyond the message type |
| Laptop app (`apps/daemon`) | Running agents, keeping session history, asking for permission, the on/off switch | Accepts no inbound connections |
| Voice worker (`apps/voice`) | Turning a spoken call into prompts and spoken summaries | Cannot approve an agent's permission request |
| Shared Go code (`packages/common`) | Message protocol, sign-in checks, error shape, HTTP middleware, logging and metrics | |

Prompts, agent replies and code pass through the relay in memory and are stored only on the laptop. The database holds accounts, laptops, plans, usage and invoices.

## 4. Code layout

The repository is organised by feature, not by technical layer.

```mermaid
flowchart LR
    root["RCAgentX"]
    root --> apps
    root --> packages["packages/common"]
    root --> supabase["supabase/migrations"]
    root --> deploy
    root --> docs

    apps --> a_api["api/internal"]
    apps --> a_relay["relay/internal"]
    apps --> a_daemon["daemon/internal"]
    apps --> a_web["web/src"]
    apps --> a_voice["voice"]

    a_api --> f1["pairing<br/>devices<br/>billing<br/>payments<br/>invoices<br/>voice<br/>platform"]
    a_relay --> f2["gateway<br/>bus"]
    a_daemon --> f3["agents<br/>approvals<br/>sessions<br/>link<br/>engine<br/>settings<br/>creds"]
    a_web --> f4["features/*<br/>shared/*<br/>app/* routes"]
    packages --> f5["protocol<br/>authn<br/>apperr<br/>httpx<br/>observe<br/>secret<br/>voicegrant"]
```

Inside each Go feature folder the files follow the same split: `handler.go` (HTTP only), the service file (rules), and tests beside the code. A new feature is a new folder; a new agent that speaks the Agent Client Protocol is one entry in `apps/daemon/internal/agents/acp_agents.go`; any other is one new file in that folder.

## 5. Inside the laptop app

```mermaid
flowchart TB
    ui["Window and tray<br/>desktop/ui"]
    engine["engine<br/>on/off, state"]
    link["link<br/>connection to the relay"]
    sessions["sessions<br/>history, waiting questions"]
    approvals["approvals<br/>local permission endpoint"]
    registry["agents registry"]
    claude["claude adapter"]
    codex["codex adapter"]
    kiro["acp adapter<br/>Kiro, Gemini CLI, Cursor CLI and nine more"]
    creds["creds<br/>OS password vault"]
    settings["settings<br/>permission mode, work folder"]

    ui --> engine
    engine --> link
    engine --> settings
    engine --> creds
    link --> sessions
    sessions --> registry
    sessions --> approvals
    registry --> claude
    registry --> codex
    registry --> kiro
    claude -->|"asks through"| approvals
    codex -->|"asks through"| sessions
    kiro -->|"asks through"| sessions
```

The permission mode has three values and is chosen on the laptop only. It cannot be changed from the phone.

```mermaid
stateDiagram-v2
    [*] --> ReadOnly
    ReadOnly --> Ask: chosen in the laptop app
    ReadOnly --> AllowChanges: chosen in the laptop app
    Ask --> ReadOnly: chosen in the laptop app
    Ask --> AllowChanges: chosen in the laptop app
    AllowChanges --> ReadOnly: chosen in the laptop app
    AllowChanges --> Ask: chosen in the laptop app

    ReadOnly: Read only. The agent may read and answer
    Ask: Ask me first. Each action is put to the person
    AllowChanges: Allow changes. File edits in the work folder
```

## 6. Inside the relay

```mermaid
flowchart LR
    b["Browser connection"] --> gw["gateway<br/>sign-in check, allow-list of message types, rate limits"]
    d["Device connection"] --> gw
    v["Voice connection<br/>limited to one laptop"] --> gw
    gw --> hub["hub<br/>who is connected here"]
    hub --> bus["bus<br/>memory, or Redis"]
    bus --> other["other relay copies"]
```

Rules the gateway enforces on every message:

- A browser may only reach laptops that belong to the signed-in account.
- Only message types on the allow-list for that direction are forwarded.
- A voice connection is scoped to one laptop and may not send person-only messages, such as a permission decision.
- A second connection from the same laptop takes over from the first.

## 7. Scaling

Every hosted service is stateless, so capacity is added by running more copies.

```mermaid
flowchart TB
    lb["Load balancer / Caddy"]
    lb --> r1["relay 1"]
    lb --> r2["relay 2"]
    lb --> r3["relay N"]
    r1 <--> redis[("Redis bus<br/>presence with a 45 s lifetime, 15 s heartbeat")]
    r2 <--> redis
    r3 <--> redis
    lb --> a1["api 1"]
    lb --> a2["api N"]
    a1 --> pg[("Postgres")]
    a2 --> pg
```

| Concern | How it is handled |
|---|---|
| Browser and laptop on different relay copies | Messages travel over the Redis bus; presence records say which copy holds a laptop |
| One relay only | The bus is in memory; Redis is not needed |
| Several API copies | No shared memory; plan and settings cache is per copy and lasts 30 seconds |
| Two requests for the same person at once | Per-person advisory locks in Postgres for call starts, subscriptions and invoices |
| Background sweeps on several copies | Rows are taken with `for update skip locked` |
| Isolation between accounts | Every query is filtered by the signed-in account; the relay routes only within one account |

## 8. Security model

```mermaid
flowchart LR
    subgraph untrusted["Untrusted"]
        net["Internet"]
        page["Browser page"]
    end
    subgraph edge["Edge"]
        caddy["Caddy, TLS"]
    end
    subgraph trusted["Hosted services"]
        api2["api"]
        relay2["relay"]
    end
    subgraph secrets["Secrets, never leave here"]
        dbs[("Postgres")]
        keys["Service keys in environment"]
    end
    subgraph owner["Owner's laptop"]
        app["Laptop app"]
    end

    net --> caddy --> api2
    caddy --> relay2
    page -->|"short-lived sign-in token"| caddy
    app -->|"device token, stored hashed on the server"| caddy
    api2 --> dbs
    api2 --> keys
```

| Asset | Protection |
|---|---|
| Account | Supabase Auth; the API and relay verify every token themselves |
| Device token | Random, shown to nobody, kept in the OS password vault; the database stores only its hash; revocable per laptop |
| Database | Row level security on with no policies, and all grants removed from public roles, so only the services can read it |
| Power to change files | Decided on the laptop; a stolen phone session cannot raise it |
| Permission answers | Only a signed-in person can send one; a voice call cannot; no answer within 4 minutes means no |
| Payment details | Entered on Razorpay; never reach this system |
| Webhooks | Razorpay and LiveKit calls are verified by signature before anything is read |
| Browser | Content Security Policy limits scripts, frames and connections to named hosts |
| Requests | 16 KB body limit, per-address and per-person rate limits, strict input checks |

## 9. Observability

```mermaid
flowchart LR
    api3["api"] -->|"/metrics, private address"| prom["Prometheus"]
    relay3["relay"] -->|"/metrics, private address"| prom
    voice3["voice"] --> prom
    prom --> alerts["Alert rules<br/>deploy/monitoring/alerts.yml"]
    api3 -->|"error-level log lines"| sentry["Sentry"]
    relay3 --> sentry
    web3["web"] --> sentry
    api3 -->|"JSON logs with request id"| logs["Container logs"]
```

Logs never contain request bodies, prompts, tokens or headers. Every response carries a request id that also appears in the log line.

## 10. Key decisions

| Decision | Reason |
|---|---|
| The laptop dials out; nothing dials in | Works behind home routers and office firewalls, and leaves no open port to attack |
| Relay stores nothing | Code and prompts stay on the owner's machine; a database breach exposes none of it |
| Go for API, relay and laptop app | One language, small static binaries, very many concurrent connections per server |
| Voice as a separate Python service | The speech and agent libraries are Python; it can scale and fail on its own |
| Supabase for sign-in and Postgres | Standard, audited sign-in; plain Postgres underneath |
| Admin as a separate application | Staff tooling shares no code and no deployment with the product; it has its own database role |
| Prices and limits in the database | Changed from the admin app without a release |
| Invoices are immutable rows | They are tax records; details are copied in at the moment of issue |

## Reliability and speed

These parts sit in `packages/common` and are used by the API. The admin API keeps its own copies under `api/internal/common`, because the two applications share no code.

| Part | Where | What it does |
|---|---|---|
| Compression | `httpx/compress.go` | Sends JSON as Brotli, or gzip for clients that only take that. Bodies under 1 KB, images and event streams are left alone. |
| Pagination | `page/` | List endpoints take `?limit=` and `?cursor=` and answer with `next_cursor`. The cursor names the last row sent, so paging stays correct while rows are added. |
| Cache | `cache/` | Keeps the price list for a minute. Shared through Redis when `REDIS_URL` is set, otherwise in memory. A cache that is down never fails a request. |
| Idempotency keys | `idempotency/` | A request that changes something may carry an `Idempotency-Key` header. The first one does the work; a repeat gets the stored answer. Keys belong to one account, live 24 hours in `public.idempotency_keys`, and server errors are never stored. |
| Job queue | `jobs/` | Work that should not hold up a request is a row in `public.jobs`. Workers take jobs with `FOR UPDATE SKIP LOCKED`, retry with a growing wait, and keep a job as `dead` after its last attempt. Invoices are issued this way. |
| Circuit breakers | `breaker/` | After several failures in a row, calls to Razorpay or an AI provider fail at once for a short time instead of each waiting for a timeout. The support assistant moves to the next provider. |
| Tracing | `observe/tracing.go` | With `OTEL_EXPORTER_OTLP_ENDPOINT` set, each request and each outside call is an OpenTelemetry span, named by route pattern. Query strings and bodies are never recorded. |
| Rollback | `.github/workflows/verify-deploy.yml` | After a push to main, checks the live API, relay and website, and puts the previous version back on Render and Netlify if they do not answer properly. |

Metrics added for these: `rcagentx_jobs`, `rcagentx_job_attempts_total`, `rcagentx_job_duration_seconds` and `rcagentx_breaker_state_changes_total`.
