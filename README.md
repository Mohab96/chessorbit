<p align="center">
  <a href="https://github.com/Mohab96/chessorbit">
    <img src="assets/chessorbit-banner.svg" alt="ChessOrbit — don't just see the blunder, understand the game" width="800" />
  </a>
</p>

<h1 align="center">ChessOrbit</h1>

<p align="center">
  <strong>Chess analysis that answers the only question that matters: why did I win or lose this game?</strong><br />
  Import your games from Lichess or Chess.com (or paste a PGN), let Stockfish evaluate every move, and get a phase-by-phase accuracy breakdown, annotated critical moments, detected concept weaknesses (hanging pieces, forks, pins, pawn structure, …), and optional AI-written narratives — plus a puzzle trainer that drills your actual weaknesses.
</p>

<p align="center">
  <a href="#features">Features</a> ·
  <a href="#quick-start-bare-metal">Quick start</a> ·
  <a href="#testing">Testing</a> ·
  <a href="#deployment-single-vps-spec-13">Deployment</a> ·
  <a href="spec.md">Spec</a>
</p>

The full product specification lives in [`spec.md`](spec.md).

## Features

- **Auth** — email + password (bcrypt + JWT in an httpOnly cookie). No OAuth, no payments (v1).
- **Import** — Lichess and Chess.com sync (scheduler in the worker) plus manual PGN upload.
- **Analysis** — Stockfish (UCI subprocess pool) evaluates every ply, stored White's perspective.
  Per-game accuracy overall and per phase (opening / middlegame / endgame), critical moments with
  tags, another-side titles and explanations.
- **Dashboard** — win rate, accuracy trend, weakness profile ranked over a 90-day window,
  concept pills, a swappable pattern-spotlight deck.
- **Game review** — board stepping, eval curve with bands + critical-moment dots, moment cards,
  and a “documentary” mode that walks a game moment by moment.
- **Train** — Lichess puzzle database import; sessions built around your weakest concepts.
- **Narratives & commentary (optional)** — two LLM calls per game write the diagnosis story and the
  per-moment documentary commentary; every generated sentence is fact-checked against the game's
  moves and numbers, repaired once, and falls back to a deterministic story. Without an API key
  narrative jobs complete silently and everything else still works.

## Quick start (bare metal)

Prerequisites: Go 1.26+, Node 20+, PostgreSQL 16+, Stockfish 16+ (`scripts/install_stockfish.sh`
installs a build into `~/.local/bin`), `zstd` for the puzzle dump.

```bash
createdb chessorbit                    # or: psql -c 'CREATE DATABASE chessorbit'
cp .env.example .env                   # then adjust DATABASE_URL / JWT_SECRET
make migrate                           # apply SQL migrations
make seed                              # demo user + pre-analyzed fixture games (no engine needed)

make run-api                           # terminal 1 — API on :8787
make run-worker                        # terminal 2 — needs Stockfish on PATH

cd web && npm ci && npm run dev        # terminal 3 — web on :5173 (proxies /api to :8787)
```

Demo account after `make seed`: `demo@chessorbit.local` / `chessorbit123` — three analyzed games
(one win with high accuracy, one loss with a tagged blunder, one clean win) served straight from
`app/testdata/fixtures/*.json`. The frontend also has a built-in mock mode (`VITE_USE_MOCKS=1`).

## Quick start (Docker)

```bash
make dev          # docker-compose.dev.yml: Postgres + migrate + API + worker + web
```

Web on `:5173`, API on `:8787`, Postgres on `:5433`. Set any LLM provider key
(`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, `XAI_API_KEY`, `DEEPSEEK_API_KEY`, …)
in the environment to enable narratives.

To open the dev app through Tailscale Serve, allow your device's exact MagicDNS hostname:
`VITE_ALLOWED_HOSTS=apollo.tail0cd5ad.ts.net make dev`.

## Make targets

| Target | What it does |
| --- | --- |
| `make dev` / `make down` | start/stop the Docker dev stack |
| `make migrate` | apply migrations (`app/cmd/admin migrate`) |
| `make seed` | demo user + pre-analyzed fixtures (idempotent, engine-free) |
| `make backfill-narratives` | queue narratives for analyzed games missing one |
| `make test` | backend `go test ./...` + frontend `vitest` |
| `make build` | Go binaries into `app/bin/` + web production bundle |
| `make run-api` / `make run-worker` | run the two processes locally |
| `make import-puzzles` | download + import the Lichess puzzle database |
| `make deploy` | pull, build, apply database migrations, restart `app-api`/`app-worker` (VPS procedure, spec §13) |

## Configuration

Everything is environment-driven (see `app/internal/config/config.go` and `.env.example`).

| Variable | Default | Notes |
| --- | --- | --- |
| `CHESSORBIT_ENV` | `dev` | `prod` refuses the default `JWT_SECRET` |
| `PORT` | `8787` | API port (8787 chosen because 8080 is often taken) |
| `DATABASE_URL` | local socket `chessorbit` | `postgres:///chessorbit?host=/var/run/postgresql` |
| `JWT_SECRET` | dev value | must be set in prod |
| `STOCKFISH_PATH` / `POOL_SIZE` / `DEPTH` | `stockfish` / 2 / 18 | worker only |
| `ANALYSIS_MAX_PLIES` | 0 (all) | shorten dev analyses |
| `CRITICAL_CP_THRESHOLD` | 100 | centipawn loss that makes a moment |
| `TIME_PRESSURE_SECONDS` | 180 | clock below this tags “time pressure” |
| `WEAKNESS_WINDOW_DAYS` | 90 | dashboard weakness window |
| `NARRATIVE_MIN_INTERVAL_MS` | 6000 | pacing between LLM narrative calls (free-tier rate limits) |
| `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` / `GEMINI_API_KEY` / `XAI_API_KEY` / `DEEPSEEK_API_KEY` / `OPENROUTER_API_KEY` / `GROQ_API_KEY` | — | narrative LLM; first key found wins |
| `LLM_PROVIDER` / `LLM_MODEL` / `LLM_API_KEY` / `LLM_BASE_URL` | provider defaults | pin a provider/model, or any OpenAI-compatible endpoint |
| `ADMIN_EMAILS` | — | comma-separated emails promoted to admin when the API starts |
| `EMAIL_PROVIDER` / `EMAIL_API_KEY` / `EMAIL_FROM` | `log` / — / local sender | `log` prints links in dev; `brevo` and `resend` use APIs, `gmail` uses Gmail SMTP |
| `SMTP_HOST` / `SMTP_PORT` / `SMTP_USERNAME` / `SMTP_PASSWORD` / `SMTP_FROM` | `smtp.gmail.com` / `587` / — / — / `EMAIL_FROM` | Gmail SMTP credentials; use a Google app password |
| `BASE_URL` | `http://localhost:5173` | frontend origin used in verification and reset links |
| `REQUIRE_EMAIL_VERIFICATION` | false in dev, true in prod | require verification before imports and analysis |
| `TRUST_PROXY` | false | trust forwarded client IP headers only behind a proxy that overwrites them |
| `METRICS_TOKEN` | — | optional bearer token protecting `/metrics` |

### Public app and admin tools

The public site is at `/`, with `/privacy`, `/terms`, and `/feedback`. Users can try the seeded
read-only demo from `/login`, request password resets, and verify email from links sent by the
configured email provider. In development, `EMAIL_PROVIDER=log` writes verification and reset links
to the API log.

Set `ADMIN_EMAILS=you@example.com` to promote that account to admin. Existing accounts are promoted
at API startup; accounts created later are promoted during signup or their next login. The
admin workspace at `/admin` includes account management, first-party product analytics, service
health and alerts, load-test reports, feedback and abuse queues, runtime switches, and an audit log.
The `/metrics` endpoint exposes Prometheus text metrics; an optional `METRICS_TOKEN` protects it.

### Narrative providers

Narratives are the only LLM feature (analysis itself is rule-based). Any one of these keys enables
them; the first found wins, in this order:

| Key env var | Provider | Default model |
| --- | --- | --- |
| `ANTHROPIC_API_KEY` | Anthropic (Messages API) | `claude-sonnet-latest` |
| `OPENAI_API_KEY` | OpenAI | `gpt-5.4-mini` |
| `GEMINI_API_KEY` (or `GOOGLE_API_KEY`) | Google Gemini (native API) | `gemini-flash-lite-latest` |
| `XAI_API_KEY` (or `GROK_API_KEY`) | xAI Grok | `grok-4.7` |
| `DEEPSEEK_API_KEY` | DeepSeek | `deepseek-flash` |
| `OPENROUTER_API_KEY` | OpenRouter | `openrouter/auto` |
| `GROQ_API_KEY` | Groq | `llama-3.3-70b-versatile` |

Overrides: `LLM_PROVIDER=anthropic|openai|gemini|xai|deepseek|openrouter|groq` picks a provider
explicitly (aliases like `claude`, `chatgpt`, `google`, `grok` work), `LLM_MODEL=<id>` overrides
the model, and the per-provider model vars (e.g. `ANTHROPIC_MODEL`) still work. `LLM_API_KEY` +
`LLM_MODEL` + `LLM_BASE_URL` point narratives at **any** OpenAI-compatible endpoint — Ollama
(`LLM_BASE_URL=http://localhost:11434/v1`), LiteLLM, vLLM, or a self-hosted gateway. Without any
key, analysis still runs; narratives are simply skipped.

Games that were analyzed while no key was configured keep working without a narrative; backfill
them any time after setting a key with
`docker compose exec api /usr/local/bin/admin backfill-narratives` (bare metal:
`make backfill-narratives`). New games get a narrative as soon as analysis finishes.

Analysis tunables live in `app/internal/analysis/constants.go`; all user-facing brand strings in
`web/src/brand.ts`.

## Repository layout

```
app/                        Go module
  cmd/server | worker | admin
  internal/api              chi routes, handlers, middleware, DTOs
  internal/auth             bcrypt + JWT cookie middleware
  internal/ingest           pgn.go, lichess.go, chesscom.go, service.go
  internal/engine           Stockfish UCI wrapper + pool
  internal/analysis         eval, accuracy, phases, tags, moments, titles, pipeline
  internal/jobs             Postgres job queue (FOR UPDATE SKIP LOCKED), worker, scheduler
  internal/narrative        prompt builder + Anthropic client
  internal/store            SQL repository layer + migrations runner
  internal/training         puzzle queries, queue generation, theme mapping
  internal/fixtures         export/seed analyzed games as committed JSON
  migrations/               NNNN_name.sql
  scripts/                  import_puzzles, fetch_test_pgn, list_puzzle_themes, install_stockfish
  testdata/                 fixture games (pgn/, fixtures/) — used by tests and `make seed`
web/                        React + Vite + TypeScript + Tailwind
deploy/                     nginx.conf.example, systemd units, backup.sh
docker-compose.dev.yml
```

## Testing

```bash
make test-backend     # go test ./...  (engine tests auto-skip without Stockfish)
make test-frontend    # vitest (component + mock-data legality checks)
cd web && npm run validate:mocks   # replays every mock game/puzzle through chess.js legally
```

Fixtures under `app/testdata/fixtures/` are committed snapshots of real engine analyses, so
`make seed` never needs Stockfish. Regenerate them after contract changes with:

```bash
cd app && go run ./cmd/admin export-fixtures   # snapshots all analyzed demo games
```

## Puzzles

```bash
make import-puzzles                     # full Lichess dump (~300 MB download)
cd app && go run ./cmd/admin import-puzzles -csv /tmp/puzzles.csv -limit 5000
```

The importer normalizes the official dump convention (FEN before the setup move; solver moves at
even indexes of `Moves[1:]`) into the same shape the Lichess API returns — verified against real
dump rows in `internal/training/train_test.go`.

## Deployment (single VPS, spec §13)

1. Copy `deploy/nginx.conf.example` into nginx, adjust the domain, run certbot.
2. Install `deploy/app-api.service.example` and `deploy/app-worker.service.example` as systemd
   units (`app-api`, `app-worker`), with `/etc/chessorbit/env` holding the production variables.
3. Deploy with `make deploy`; roll back with `git checkout <prev> && make deploy`.
4. Nightly database backups: `deploy/backup.sh` via cron.

## License

Private project — not yet licensed for distribution.
