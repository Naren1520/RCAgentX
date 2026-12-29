# RCAgentX

Reach the coding agents running on your laptop from your phone. Start an agent such as Claude Code, walk away, then open the website to see what it did and send the next task. A small daemon keeps the laptop connected.

## Tech stack

- **Backend:** Go (API, WebSocket relay, laptop daemon)
- **Website:** Next.js, React, TypeScript, Tailwind CSS
- **Database and auth:** Supabase (Postgres, Supabase Auth)

## Run locally

Needs Go, Node.js, pnpm, Docker and the Supabase CLI.

```sh
supabase start
cp .env.example .env
cp apps/web/.env.example apps/web/.env.local   # paste the publishable key from `supabase status`

go run ./apps/api/cmd/api
go run ./apps/relay/cmd/relay
pnpm --dir apps/web install
pnpm --dir apps/web dev

go build -o bin/rcagentx ./apps/daemon/cmd/rcagentx
bin/rcagentx pair
bin/rcagentx run --dir path/to/project
```

The website runs at http://localhost:3000.

## Built by

Naren S J
narensonu1520@gmail.com
8296833381
