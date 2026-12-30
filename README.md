<p align="center">
  <img src="apps/web/public/logo.png" alt="RCAgentX logo" width="112" />
</p>

<h1 align="center">RCAgentX</h1>

<p align="center">
  Reach the coding agents running on your laptop from your phone.
</p>

<p align="center">
  <a href="https://rc-agentx.netlify.app">Website</a>
  &nbsp;|&nbsp;
  <a href="docs/README.md">Documentation</a>
  &nbsp;|&nbsp;
  <a href="deploy/README.md">Deployment</a>
  &nbsp;|&nbsp;
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <a href="https://github.com/Naren1520/RCAgentX/actions/workflows/ci.yml"><img alt="CI status" src="https://img.shields.io/github/actions/workflow/status/Naren1520/RCAgentX/ci.yml?branch=main&label=CI&style=for-the-badge&labelColor=14261d" /></a>
  <img alt="License proprietary" src="https://img.shields.io/badge/License_proprietary-14261d?style=for-the-badge" />
  <img alt="Platforms Windows macOS Linux" src="https://img.shields.io/badge/Platforms_Windows_macOS_Linux-14261d?style=for-the-badge" />
</p>

Start an agent such as Claude Code, walk away, then open the website to see what it did and send the next task, or call it and talk. A small desktop app keeps the laptop connected, with an on/off switch.

## What it does

| | |
|---|---|
| **Read** | See the commands an agent ran, the files it changed and its own summary |
| **Send** | Type the next task from your phone and it starts on the laptop, in the same conversation |
| **Approve** | When the laptop is set to ask first, every command and file change waits for your tap |
| **Call** | Talk to your laptop, hear a short answer and give the next task out loud |

## How it works

The laptop app connects outward to the relay, so no port is opened on the laptop. The relay passes messages between the laptop and your phone and does not store them.

```mermaid
flowchart LR
    subgraph You["Your phone"]
        Web["Website<br/>Next.js"]
    end

    subgraph Cloud["RCAgentX servers"]
        API["API<br/>Go"]
        Relay["Relay<br/>Go, WebSocket"]
        Voice["Voice worker<br/>Python"]
    end

    subgraph Laptop["Your laptop"]
        App["Laptop app<br/>Go, Wails"]
        Agents["Coding agents<br/>Claude Code and others"]
    end

    DB[("Supabase<br/>Postgres and Auth")]
    LK["LiveKit"]

    Web -- "sign in" --> DB
    Web -- "plans, pairing, invoices" --> API
    Web <-- "live messages" --> Relay
    App <-- "outbound connection" --> Relay
    App --> Agents
    API --> DB
    Relay --> DB
    Web <-- "voice call" --> LK
    Voice <--> LK
    Voice <-- "tasks and answers" --> Relay
```

Sending a task when the laptop is set to ask first:

```mermaid
sequenceDiagram
    autonumber
    participant P as Phone
    participant R as Relay
    participant L as Laptop app
    participant A as Agent

    P->>R: Send task
    R->>L: Pass it on
    L->>A: Start the task
    A->>L: Wants to run a command
    L->>R: Ask the owner
    R->>P: Show the request
    P->>R: Allow once
    R->>L: Answer
    L->>A: Run it
    A->>L: Result
    L->>R: Stream what happened
    R->>P: Show it live
```

## Tech stack

<p>
  <img alt="Go" src="https://img.shields.io/badge/Go-14261d?style=for-the-badge&logo=go&logoColor=f4c20d" />
  <img alt="Next.js" src="https://img.shields.io/badge/Next.js-14261d?style=for-the-badge&logo=nextdotjs&logoColor=f4c20d" />
  <img alt="React" src="https://img.shields.io/badge/React-14261d?style=for-the-badge&logo=react&logoColor=f4c20d" />
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-14261d?style=for-the-badge&logo=typescript&logoColor=f4c20d" />
  <img alt="Tailwind CSS" src="https://img.shields.io/badge/Tailwind_CSS-14261d?style=for-the-badge&logo=tailwindcss&logoColor=f4c20d" />
  <img alt="Python" src="https://img.shields.io/badge/Python-14261d?style=for-the-badge&logo=python&logoColor=f4c20d" />
  <img alt="Wails" src="https://img.shields.io/badge/Wails-14261d?style=for-the-badge&logo=wails&logoColor=f4c20d" />
</p>
<p>
  <img alt="Supabase" src="https://img.shields.io/badge/Supabase-14261d?style=for-the-badge&logo=supabase&logoColor=f4c20d" />
  <img alt="PostgreSQL" src="https://img.shields.io/badge/PostgreSQL-14261d?style=for-the-badge&logo=postgresql&logoColor=f4c20d" />
  <img alt="Redis" src="https://img.shields.io/badge/Redis-14261d?style=for-the-badge&logo=redis&logoColor=f4c20d" />
  <img alt="LiveKit" src="https://img.shields.io/badge/LiveKit-14261d?style=for-the-badge&logo=livekit&logoColor=f4c20d" />
  <img alt="Gemini" src="https://img.shields.io/badge/Gemini-14261d?style=for-the-badge&logo=googlegemini&logoColor=f4c20d" />
  <img alt="Sarvam" src="https://img.shields.io/badge/Sarvam-14261d?style=for-the-badge" />
  <img alt="Razorpay" src="https://img.shields.io/badge/Razorpay-14261d?style=for-the-badge&logo=razorpay&logoColor=f4c20d" />
</p>
<p>
  <img alt="Docker" src="https://img.shields.io/badge/Docker-14261d?style=for-the-badge&logo=docker&logoColor=f4c20d" />
  <img alt="GitHub Actions" src="https://img.shields.io/badge/GitHub_Actions-14261d?style=for-the-badge&logo=githubactions&logoColor=f4c20d" />
  <img alt="Render" src="https://img.shields.io/badge/Render-14261d?style=for-the-badge&logo=render&logoColor=f4c20d" />
  <img alt="Netlify" src="https://img.shields.io/badge/Netlify-14261d?style=for-the-badge&logo=netlify&logoColor=f4c20d" />
</p>

| Part | Technology |
|---|---|
| Backend | Go (API, WebSocket relay) |
| Laptop app | Go, Wails (native window, tray icon), OS password vault |
| Website | Next.js, React, TypeScript, Tailwind CSS |
| Voice calls | Python, LiveKit Agents, Sarvam (speech), Gemini with a fallback model |
| Database and auth | Supabase (Postgres, Supabase Auth) |
| Payments | Razorpay |
| Hosting | Render (API, relay), Netlify (website) |

## Project structure

```
apps/api/      HTTP API (Go)
apps/relay/    WebSocket relay between laptops and phones (Go)
apps/daemon/   Laptop app (Go, Wails)
apps/voice/    Voice worker (Python)
apps/web/      Website (Next.js)
packages/      Go code shared by the apps
supabase/      Database migrations and local setup
docs/          Documentation
deploy/        Hosting files
```

## Run locally

Needs Go, Node.js, pnpm, Docker and the Supabase CLI.

```sh
cp supabase/.env.example supabase/.env
supabase start
cp .env.example .env
cp apps/web/.env.example apps/web/.env.local   # paste the publishable key from `supabase status`

go run ./apps/api/cmd/api
go run ./apps/relay/cmd/relay
pnpm --dir apps/web install
pnpm --dir apps/web dev

# Laptop app (Windows shown; it signs in through the website)
go build -tags desktop,production -ldflags "-H windowsgui" -o bin/RCAgentX.exe ./apps/daemon/cmd/rcagentx-desktop
RCAGENTX_SKIP_INSTALL=1 bin/RCAgentX.exe
```

The website runs at http://localhost:3000. Account emails sent locally land in the test inbox at http://127.0.0.1:54324.

Voice calls (optional) also need Python 3.11+, a Sarvam API key and a Gemini API key (a fallback provider such as Grok is optional). Fill in the `LIVEKIT_*` and `VOICE_GRANT_SECRET` lines in `.env` first.

```sh
docker run -d -p 7880:7880 -p 7881:7881 -p 7882:7882/udp livekit/livekit-server --dev --bind 0.0.0.0 --node-ip 127.0.0.1

cd apps/voice
python -m venv .venv
.venv/Scripts/pip install -r requirements.txt   # .venv/bin/pip on macOS and Linux
cp .env.example .env
.venv/Scripts/python main.py dev
```

The full run guide, architecture, network, data model and workflows are in [docs](docs/README.md).

Hosting it, releasing the laptop app, and setting up email, error reports and alerts, is in [deploy/README.md](deploy/README.md).

## Contributing and security

How to work on the code is in [CONTRIBUTING.md](CONTRIBUTING.md). Report a security problem privately as described in [SECURITY.md](SECURITY.md). For help, see [SUPPORT.md](SUPPORT.md).

## License

Not open source. All rights reserved: no part of this code may be used, copied or changed without written permission. See [LICENSE](LICENSE).

## Built by

Naren S J
narensonu1520@gmail.com
8296833381
