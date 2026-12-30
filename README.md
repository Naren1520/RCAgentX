# RCAgentX

Reach the coding agents running on your laptop from your phone. Start an agent such as Claude Code, walk away, then open the website to see what it did and send the next task, or call it and talk. A small desktop app keeps the laptop connected, with an on/off switch.

## Tech stack

- **Backend:** Go (API, WebSocket relay)
- **Laptop app:** Go, Wails (native window, tray icon), OS password vault
- **Website:** Next.js, React, TypeScript, Tailwind CSS
- **Voice calls:** Python, LiveKit Agents, Sarvam (speech), Gemini with a fallback model
- **Database and auth:** Supabase (Postgres, Supabase Auth)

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

## License

Not open source. All rights reserved: no part of this code may be used, copied or changed without written permission. See [LICENSE](LICENSE).

## Built by

Naren S J
narensonu1520@gmail.com
8296833381
