# RCAgentX web

The Next.js site: landing page, sign-in, laptop pairing and the session workspace.

```sh
cp .env.example .env.local   # public values only; see the comments in the file
pnpm install
pnpm dev                     # http://localhost:3000
```

Checks: `pnpm exec tsc --noEmit && pnpm lint && pnpm build`

Structure: `src/app` holds thin routes, `src/features` holds one folder per feature (auth, devices, pairing, sessions), and `src/shared` holds the UI controls, Supabase clients and API client. Setup for the whole project is in the [root README](../../README.md).
