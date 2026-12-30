# Contributing

RCAgentX is proprietary software (see [LICENSE](LICENSE)). This guide is for people who have been given access to work on it. Outside pull requests are not accepted.

## Setting up

Follow [docs/running.md](docs/running.md). In short: Go, Node with pnpm, Docker and the Supabase CLI; copy each `.env.example` to its real name and fill it in.

## Making a change

1. Create a branch from `main`. Name it by purpose: `feat/short-name`, `fix/short-name` or `docs/short-name`.
2. Keep the change to one thing. A fix and an unrelated tidy-up are two pull requests.
3. Run the checks below before you push.
4. Open a pull request into `main` and fill in the template. A code owner must approve it before it is merged.

Never commit directly to `main`.

## Checks that must pass

```powershell
gofmt -l apps packages
go vet ./...
go test ./apps/... ./packages/...
```

```powershell
cd apps/web; pnpm exec tsc --noEmit; pnpm lint; pnpm test
```

```powershell
cd apps/voice; .venv\Scripts\python -m unittest discover -s tests
```

`gofmt -l` must print nothing.

CI runs the same checks on every pull request.

## Where things go

| Folder | Holds |
|---|---|
| `apps/api` | The HTTP API (Go). One folder per feature under `internal/` |
| `apps/relay` | The WebSocket relay between laptops and phones (Go) |
| `apps/daemon` | The laptop app |
| `apps/voice` | The voice worker (Python) |
| `apps/web` | The website (Next.js). One folder per feature under `src/features/` |
| `packages` | Go code shared by the apps |
| `supabase/migrations` | Database migrations |
| `docs` | Documentation |

The admin application is a separate repository and shares no code with this one.

## Rules that are not optional

- **No secrets in git.** Keys and passwords live only in the git-ignored `.env` files. A new setting gets an empty line and a comment in the matching `.env.example`.
- **Database changes are migrations.** Add a new numbered file; never edit one that has already been applied.
- **Errors are handled, not swallowed.** Say what failed and what the person can do about it.
- **Design.** Flat colour only: no gradients, glow or glass effects, and no blue or purple. Use the colours and components already in the project.
- **Writing.** Plain language in the interface and in the docs. No emojis.
- **Line endings** are set by `.gitattributes`; do not override them in your editor.

## Commit messages

One short line in the imperative, for example `Add invoice export`. Add a body when the reason is not obvious from the change.

## Changelog

A change that people using the product will notice gets a line under "Unreleased" in [CHANGELOG.md](CHANGELOG.md).
