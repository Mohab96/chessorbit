# Chess Game Analysis SaaS — Complete Build Specification

> **Working title:** "ChessOrbit" *(placeholder — see §2.5.10; keep all brand strings in one config file so renaming is trivial)*
> **Doc version:** 1.0 · October 2026 · Status: ready for implementation
> **Audience:** the implementing AI agent + the solo developer.
> **Single source of truth:** if code and this document disagree, either fix the code or update this document — never let them drift silently.

---

## Table of contents

0. [How to use this document (for the implementing agent)](#0-how-to-use-this-document)
1. [Product overview](#1-product-overview)
2. [Architecture & stack](#2-architecture--stack)
3. [Game ingestion](#3-game-ingestion)
4. [Analysis pipeline (the core)](#4-analysis-pipeline-the-core)
5. [Feature specs (user-facing)](#5-feature-specs-user-facing)
6. [Database schema](#6-database-schema)
7. [API reference](#7-api-reference)
8. [Frontend architecture](#8-frontend-architecture)
9. [External integrations reference](#9-external-integrations-reference)
10. [Non-functional requirements](#10-non-functional-requirements)
11. [Explicitly out of scope for v1](#11-explicitly-out-of-scope-for-v1)
12. [Testing strategy](#12-testing-strategy)
13. [Deployment & operations](#13-deployment--operations)
14. [Build order — milestones with acceptance criteria](#14-build-order--milestones-with-acceptance-criteria)
15. [Cost model](#15-cost-model)
16. [Appendix A — Developer workflow (iPhone-first)](#appendix-a--developer-workflow-iphone-first)
17. [Appendix B — v2 roadmap parking lot](#appendix-b--v2-roadmap-parking-lot)
18. [Appendix C — Glossary](#appendix-c--glossary)

---

## 0. How to use this document

- **Read the whole document before writing code.** It is ordered so that each section gives the context needed for the next.
- **Implement milestone by milestone** using §14. Stop after each milestone, run its acceptance checks, write a short summary (what changed, what's tested, what's next), then continue only if the checks pass.
- **Locked decisions are in §2.5.** Do not substitute the stack, the engine, or the architecture without the human's approval. Everything not marked locked is a suggestion.
- **All tuning constants** (eval depth, critical-move threshold, time-pressure threshold, accuracy constants, weakness-profile scaling) MUST live in a single Go file (`internal/analysis/constants.go`) or config, never scattered through the code. They will be tuned after real users exist.
- **Items marked ⚑ VERIFY** must be checked against live documentation or real behavior at implementation time (the agent can fetch docs with its web tools). Do not block on them; use the fallback noted next to the marker.
- When something is genuinely ambiguous, **choose the simplest option that satisfies the acceptance criteria**, write the choice (and the alternative) in `docs/open-questions.md`, and keep moving.
- **Ready-to-paste first prompt for the build agent:**

  > You are implementing the product specified in `spec.md`. Start with Milestone M0 in §14. Locked decisions (§2.5) may not change without approval. After each milestone: run its acceptance checks, run the test suite, and summarize what changed, what's tested, and what's next. Keep `docs/open-questions.md` updated.

---

## 1. Product overview

### 1.1 One-liner

A web app that ingests your online chess games, analyzes them with Stockfish, and tells you **the story** of each game — why you won or lost — then aggregates those stories into a **weakness profile** and feeds you **targeted puzzles** for exactly the concepts that are costing you rating.

### 1.2 The two layers of value

1. **Per-game story.** Not a list of 12 blunders, but a coherent chessorbit: 3-paragraph narrative + up to 5 "critical moments" with concept tags + an interactive "documentary mode" that replays the game and pauses at the turning points. This answers: *"Why did I lose this game?"*
2. **Cross-game pattern.** A weakness profile built from concept tags across all your games, with an estimated ELO cost per weakness, phase-by-phase accuracy, and a "pattern spotlight" deck of deeper cross-game insights. This answers: *"Why do I keep losing?"*
3. **The loop that closes it:** Play → ingest → analysis → understanding → targeted training → play better. The training module turns each weakness into a puzzle session drawn from the Lichess puzzle database, filtered to your rating.

### 1.3 Why this, vs existing tools (positioning)

- **chess.com Game Review / Lichess analysis:** move-by-move verdicts and an accuracy number. No cross-game concept profile, no story, no training loop tied to *your* losses.
- **Aimchess / DecodeChess:** closest competitors. Differentiation: (a) Documentary Mode — an interactive narrated replay, not a report; (b) concept-level weakness profile with ELO costs, computed from your games; (c) the training loop is wired directly from the weakness profile to puzzles; (d) price undercut (cheap to run, see §15).
- **Coaches:** the real competition. We are not replacing a coach; we are the thing you use between lessons, or instead of lessons at $30–60/month price points.

### 1.4 Target user

- Club-level players, **1200–2000 ELO** on chess.com or Lichess.
- Play 3+ games per week, mostly blitz/rapid, no coach, stuck at a rating for months.
- They already know *that* they blunder. They don't know *what pattern* keeps causing it or what to study.
- Jobs-to-be-done: "Tell me what went wrong, like a coach would." / "Tell me what to study next." / "Show me I'm actually improving."

### 1.5 MVP definition of done (the end-to-end acceptance scenario)

A user can:

1. Register, connect their Lichess (or chess.com) username, see "importing your last 50 games" progress.
2. Within ~1–2 hours (background), see all games analyzed: result, accuracy, opening.
3. Open a loss and see: a one-paragraph diagnosis ("Game diagnosis", expandable), the eval curve with phase bands, up to 5 key moments with concept pills, and an interactive board to step through the game.
4. Press "Watch documentary": the game auto-replays, pauses at each critical moment, shows what happened + what should have been played (with best-move arrow), then continues.
5. Open the dashboard: win rate trend, accuracy by phase, top-3 weakness profile with estimated ELO costs, and a pattern spotlight deck (one card at a time).
6. Click "Train" on a weakness (e.g., "fork") → solve 10 puzzles rated near their level → attempts recorded.
7. Come back a week later and see puzzle solve-rates per concept on the dashboard.

That scenario working end-to-end on a phone browser = MVP shipped.

---

## 2. Architecture & stack

### 2.1 System diagram

```
┌─────────────────────────────── Hetzner CX22 VPS (Ubuntu 24.04) ───────────────────────────────┐
│                                                                                                 │
│  nginx :443                                                                                     │
│   ├── /            → static files (React build, /var/www/app)                                   │
│   └── /api/*       → Go HTTP server :8080                                                       │
│                                                                                                 │
│  systemd: app-api.service        (Go server: REST API)                                          │
│  systemd: app-worker.service     (Go worker: job queue, scheduler)                              │
│                                                                                                 │
│  app-worker                                                                                     │
│   ├── ingest jobs   → Lichess API / chess.com API (outbound HTTPS)                              │
│   ├── analysis jobs → Stockfish pool (2 processes, UCI over stdin/stdout)                       │
│   ├── narrative jobs→ Anthropic API (outbound HTTPS)                                            │
│   └── scheduler     → daily: enqueue incremental ingestion for active users                     │
│                                                                                                 │
│  PostgreSQL 16 (localhost): all state; also acts as the job queue                               │
│                                                                                                 │
└─────────────────────────────────────────────────────────────────────────────────────────────────┘
```

### 2.2 Stack (LOCKED for v1)

| Layer | Choice | Why |
|---|---|---|
| Backend language | **Go 1.22+** | Fast, tiny memory footprint on a 4 GB VPS; trivial subprocess control for Stockfish |
| HTTP router | `go-chi/chi/v5` | stdlib-compatible, minimal |
| DB | **PostgreSQL 16** | relational data, arrays for tags, `SKIP LOCKED` job queue |
| Chess logic (server) | `notnil/chess` | PGN parsing, FEN, legal move generation |
| Engine | **Stockfish 16+**, local subprocess | free, fast, we control the cost |
| LLM | Anthropic Messages API (Claude Sonnet class) | narrative generation only |
| Frontend | **React 18 + TypeScript + Vite** | standard, fast builds |
| Board rendering | `react-chessboard` + `chess.js` | client-side stepping, arrows, highlights |
| Charts | `recharts` | eval curve with reference bands |
| Styling | Tailwind CSS | speed of iteration |
| Server state (FE) | TanStack Query | polling for analysis status, caching |
| Process mgmt | systemd, nginx, certbot | boring and reliable |

**Do NOT** introduce: Docker Swarm/K8s, Redis, Kafka, external queues, GraphQL, microservices, or a separate engine service. One small server, one worker, one DB.

### 2.3 Repo layout

```
/app                        — Go module root
  /cmd/server/main.go       — HTTP API entrypoint
  /cmd/worker/main.go       — worker entrypoint (queue + scheduler)
  /cmd/admin/main.go        — small CLI: create-user, set-password, reanalyze-all
  /internal/api/            — handlers, routes, middleware, DTOs
  /internal/auth/           — bcrypt, JWT, session cookie middleware
  /internal/ingest/         — lichess.go, chesscom.go, pgn.go (parsing/normalization)
  /internal/engine/         — stockfish.go (UCI wrapper), pool.go
  /internal/analysis/       — phases.go, moments.go, tags.go, accuracy.go,
                              narrative.go, constants.go   ← ALL tunables here
  /internal/jobs/           — queue.go (Postgres job queue), worker.go, scheduler.go
  /internal/store/          — repository layer (SQL only lives here)
  /internal/training/       — puzzle queries, queue generation, theme mapping
  /migrations/              — NNNN_name.sql (applied by cmd/admin migrate or make migrate)
  /scripts/                 — import_puzzles, fetch_test_pgn, list_puzzle_themes
  /testdata/                — golden PGNs + expected JSON fixtures (see §12)
/web                        — React app (Vite)
  /src/pages/               — Dashboard, GameList, GameReview, Documentary, Train, Settings, Login
  /src/components/          — BoardView, EvalCurve, MomentCard, ConceptPill, PuzzleBoard, ...
  /src/api/                 — typed API client, hooks
  /src/brand.ts             — ALL user-facing brand strings (product name etc.)
/deploy/                    — nginx.conf.example, *.service.example, backup.sh
/docker-compose.dev.yml     — Postgres + backend + web, for local dev
/spec.md                    — this document
README.md, Makefile
```

### 2.4 Data flow (happy path)

1. User connects `lichess` username → API enqueues **ingest job**.
2. Ingest job fetches latest games → parse + normalize → insert `games` rows (dedupe) → enqueue one **analyze job per new game**.
3. Analyze job: Stockfish evaluates every position (one query per ply) → stores `move_evals` → computes phases → detects critical moments → tags concepts → writes `critical_moments` + per-game accuracy columns → enqueues **narrative job** → sets `games.analysis_status = 'done'`.
4. Narrative job: builds the structured summary → one LLM call for the 3-paragraph debrief, plus one batched call for per-moment commentary — each answer fact-checked against the game (§4.9.1) — writes `game_narratives` and `critical_moments.commentary`.
5. Frontend polls `GET /api/games/:id` while `analysis_status != done`, then renders review + documentary (documentary is pure frontend over the same data).
6. Dashboard endpoints aggregate `critical_moments` + `move_evals` + `puzzle_attempts` on demand (no caching needed at MVP scale).

### 2.5 Locked decisions & open questions

**Locked (do not change without approval):**
1. Go + Postgres + React stack (§2.2).
2. Stockfish runs as a **local subprocess** via UCI. No cloud engine API.
3. Concept tagging is **rule-based** in v1. The LLM writes narratives only — it never decides chess content.
4. Analysis depth default = **18** (env-overridable). One Stockfish query per position; consecutive evals give cp-loss (see §4.3).
5. All evals stored **from White's perspective** (encoder documented in §4.3). Display converts to user perspective.
6. Jobs live in Postgres, `FOR UPDATE SKIP LOCKED`. No Redis.
7. Auth = email + password, bcrypt, JWT in an httpOnly cookie. No OAuth, no email verification in v1.
8. No payments in v1. Validate first.
9. No mobile app. Mobile-first responsive web only. (The founder uses an iPhone — test at 375 px width.)
10. Product name is a placeholder; brand strings centralized in `web/src/brand.ts` + one Go config constant.

**Open (decide later; don't block build):**
- Final product name + domain.
- Pricing (suggested later: free tier = last 10 games / 1 weakness; paid ~$8–12/mo = full history + training).
- Exact thresholds (constants file defaults are fine to ship).
- Whether to show estimated ELO costs publicly vs behind login (reversible).

---

## 3. Game ingestion

### 3.1 Sources

| Source | Method | Auth | Notes |
|---|---|---|---|
| Lichess | `GET https://lichess.org/api/games/user/{username}` | none (public data) | PGN stream; richest data (clocks, opening headers) |
| chess.com | `GET https://api.chess.com/pub/...` | none (public data) | needs `User-Agent` header or it may 403 |
| Manual | file upload / pasted text | user session | .pgn ≤ 1 MB |

**Filters applied to all sources:** standard chess only (skip Chess960, crazyhouse, etc.); skip games vs. engine accounts when detectable; keep `time_class` ∈ user's allowed set (default: blitz, rapid — **bullet excluded by default** because it can add noise to the weakness profile; users can enable it in Settings). Daily games may be imported but are not a selectable analysis class.

**Import limits:** first connect = most recent 50 games. Subsequent syncs = games since last sync (cap 50 per sync). If user has more history, they can press "import more" later (same endpoint, `older=1` flag = paginate backwards) — SHOULD, not MUST.

### 3.2 Lichess integration

- Endpoint: `GET https://lichess.org/api/games/user/{username}?max=50&clocks=true&opening=true&ongoing=false&rated=true`
- Send header `Accept: application/x-chess-pgn` → response is a **PGN stream** (games separated by blank lines).
- Incremental: add `since=<last_sync_ms>` (milliseconds, Lichess game timestamp of the most recent previously-fetched game).
- Politeness: unauthenticated rate limits are generous (⚑ VERIFY current limits in Lichess docs). Cap at **1 request/second per user**; one request per sync. Never parallel-hammer.
- Usernames are case-insensitive; URL-encode; validate `^[A-Za-z0-9_-]{2,30}$` before building the URL.
- The exported PGN contains: headers (`Site` with game ID in the URL, `White`, `Black`, `WhiteElo`, `BlackElo`, `Result`, `UTCDate/UTCTime`, `ECO`, `Opening`, `TimeControl`), plus `%clk 0:05:00` clock comments in the movetext.
- Data for the user: fetch the games for any username; classify user's side by matching the username (case-insensitive) against `White`/`Black` headers.

### 3.3 chess.com integration

- Requires `User-Agent: chessorbit-saas/1.0 (contact@example.com)` header on every request (swap in the real contact later). Without it, chess.com may return 403.
- Steps:
  1. `GET https://api.chess.com/pub/player/{username}/games/archives` → JSON list of monthly archive URLs (last one = current month).
  2. `GET <archive_url>` for the current month; if fewer than 50 games found, walk backwards through archives until 50 or archives exhausted.
- Each game JSON object has: `uuid`, `url`, `pgn` (full PGN string), `time_class` (`bullet|blitz|rapid|daily|chess960|...`), `rules`, `white`/`black` (with `username`, `rating`, `result`), `end_time` (epoch seconds), `time_control` (seconds string).
- Filter `rules == "chess"` for standard games.
- Politeness: ≤ 1 request/second. ⚑ VERIFY current rate limits in their published-data API docs.
- PGN from chess.com includes headers `WhiteElo`, `BlackElo`, `ECO`, `ECOUrl`, `TimeControl`, `UTCDate/UTCTime`, `Result`, and (for some games) `%clk` clock comments. Treat clocks as optional.
- Stable game ID = `uuid`.

### 3.4 Manual PGN upload

- `POST /api/games/upload` with either `multipart/form-data` (file ≤ 1 MB) or `{"pgn": "..."}`.
- Accept multi-game PGN files: parse each game, insert each.
- If headers are missing/incomplete, infer what's possible: user color from the username in Settings vs. `White`/`Black` headers (ask once in UI if ambiguous); result from `Result` header + user color; `played_at` from `Date`/`UTCDate` (fallback: upload time).
- A manual PGN the user might paste with only movetext (no headers): treat as a game where the user played White; mark `source=manual`, `external_id=null`.

### 3.5 Parsing & normalization (all sources)

Output a normalized record per game:

```
source, external_id, pgn (raw), player_color, opponent_username,
user_rating, opponent_rating, result (win|loss|draw),
opening_name, eco_code, time_control, time_class, played_at, num_moves
```

- PGN parsing with `notnil/chess` for structure; keep the **raw PGN string** in the DB (source of truth for the board).
- Clock extraction: regex the raw movetext for `\{\[%clk (\d+):(\d+):(\d+)\]\}` in order; map to ply index. Missing clocks → `clock_seconds = NULL`. Reject nothing because of missing clocks.
- `result` from the user's perspective: `win | loss | draw`.
- Variants guard: if `FEN` header present with non-standard start, or `Variant` header present, skip with `analysis_status='skipped'`.
- Time class mapping: Lichess `TimeControl` (e.g. `300+0`, `600+5`, `-` for correspondence) → `bullet` (<180s base), `blitz` (180–600s), `rapid` (600–1800s), `daily` (correspondence or `-`). chess.com provides `time_class` directly.

### 3.6 Dedupe

- Unique key: `(user_id, source, external_id)` when `external_id` is present.
- Manual uploads without external_id: hash `sha256` of normalized movetext + `UTCDate` + `White` + `Black`; store in `external_id` as `manual:<hash>`.
- If a re-import hits an existing game → skip silently (do not re-analyze).

### 3.7 Ingestion job flow

1. `POST /api/games/import {source, username}` → validates, **upserts the username into `users`**, inserts one `jobs` row `(type='ingest_lichess'|'ingest_chesscom', payload={user_id, username, older:bool})`, returns `202 {queued: true}` immediately.
2. Worker picks the job: fetch → parse → insert games (`analysis_status='pending'`) → enqueue `analyze_game` per new game → update `users.last_*_sync` → job done.
3. Failures: retry up to 3 with backoff (1 min, 5 min, 15 min); on final failure the job row keeps the error; the UI shows "import failed — retry" (which re-enqueues).
4. The user-facing message during first import: "Found N new games. Analysis runs in the background — usually done within an hour. You can close this page."

---

## 4. Analysis pipeline (the core)

### 4.1 Overview & job orchestration

`analyze_game` job (payload `{game_id}`) runs steps in order, all inside the worker:

1. Load game + PGN → generate FEN per ply (0 = start position, ply i = position before half-move i+1).
2. Stockfish eval every ply **except the final position** (for a game ending in checkmate, evaluate up to the mate; do not query a checkmated position).
3. Compute cp-loss per move, phases, accuracy per move.
4. Detect + classify + tag critical moments (non-max-suppression, cap ~8 stored).
5. Write `move_evals`, `critical_moments`, update `games` (accuracy columns, `analysis_status='done'`).
6. Enqueue `narrative_game {game_id}`.
7. On any error: `analysis_status='failed'`, job retry 3×, error stored. Frontend shows "analysis failed — retry" (re-enqueue button).

Expected performance: ~80 positions per 40-move game; ≈ 1–3 min/game at depth 18 on 2 vCPU with a pool of 2. A 50-game import ≈ 1–2.5 h background. This is fine; communicate it in the UI.

### 4.2 Stockfish wrapper (UCI)

- Binary path: `STOCKFISH_PATH` (default `/usr/bin/stockfish`; `apt install stockfish`).
- Pool: `STOCKFISH_POOL_SIZE` processes (default **2** on the 2-vCPU VPS). Each process is a long-lived subprocess owned by one goroutine:
  - startup: write `uci` → wait for `uciok` → `setoption name Threads value 1` → `setoption name Hash value 256` → `isready` → wait `readyok`.
  - per query: `position fen <FEN>` → `go depth <STOCKFISH_DEPTH>` (default 18) → read lines until `bestmove <uci> [ponder <uci>]`.
  - Keep the **last `info ... score ... pv ...` line before `bestmove`** as the result.
  - Parse both `score cp <int>` and `score mate <int>`.
  - watchdog: 30 s per position; on timeout → kill process, restart, retry that position once, then fail the job.
  - `quit` on shutdown; restart processes if they die (panic-safe wrapper).
- Score normalization to **White perspective centipawns** `eval_white`:
  - `score cp X` is from the **side to move**. If Black is to move: `eval_white = -X`. If White: `eval_white = X`.
  - Mate: `score mate N` (N>0: side to move mates in N; N<0: side to move gets mated in |N|). Encode `eval_white = ±(10000 - 10*|N|)` (+ if White delivers the mate, − if Black does).
- **Dev speed knob:** `STOCKFISH_DEPTH=12` and `ANALYSIS_MAX_PLIES=40` (analyze only the first 20 moves — dev only, never in prod) keep test loops fast.
- Concurrency: the worker runs up to `STOCKFISH_POOL_SIZE` analysis jobs concurrently; each job locks one engine process for its duration (a game is analyzed by one process sequentially — simpler, avoids interleaving).

### 4.3 Evaluations & cp-loss (definitions — implement exactly)

Definitions for a position sequence `p_0 … p_N` (ply i = move i+1). `W_k` = `eval_white` of position `p_k`.

For ply `i`, mover `M` = side to move in `p_i` (`white` if `i` even).

```
s          = +1 if M is White else -1
eval_before_white = W_i                (stored)
eval_after_white  = W_{i+1}            (stored; for the last ply use the final position’s terminal eval:
                                        0 for draw-by-agreement/stalemate, ±10000± for checkmate)
cp_loss    = max(0, s * (W_i - W_{i+1}))     (stored; from the MOVER’s perspective)
```

Sanity: a good move by White raises `W` → 0; a blunder lowers it → positive. Engine noise can produce tiny negatives → clamp to 0.

- `best_move_uci` = engine best at `p_i`; store its SAN too (`best_move_san`) via notnil/chess.
- Special flag `missed_mate`: `W_i` is a mate-for-mover score AND `W_{i+1}` is not a mate-for-mover score.
- Chart display clamps to ±1000 cp; mate scores shown as "M".

### 4.4 Phase detection

Constants (all tunable, `constants.go`):

```
OPENING_MAX_PLY   = 24        # through move 12
ENDGAME_MATERIAL  = 13        # combined non-pawn, non-king material (Q=9,R=5,B/N=3)
ENDGAME_MIN_PLY   = 60        # move 30 — alternative endgame entry
```

- `opening_end = min(ply of last known-book move + 4, OPENING_MAX_PLY)` where "known-book" uses the ECO matching data if imported (§4.4a); **if no opening book data is available, `opening_end = OPENING_MAX_PLY`**. ⚑ VERIFY: keep this simple; book matching is a SHOULD, not a MUST, for M3.
- `endgame_start` = first ply where combined non-pawn material (both sides, excluding kings/pawns; Q=9, R=5, B=3, N=3) ≤ `ENDGAME_MATERIAL`, OR (queens off the board AND ply ≥ `ENDGAME_MIN_PLY`). If never → `endgame_start = N`.
- Ply phase: `ply < opening_end → opening`; `ply >= endgame_start → endgame`; else `middlegame`.

#### 4.4a Opening name (SHOULD, independent of the above)

If the PGN has `ECO`/`Opening` headers (Lichess and chess.com exports usually do) → use them. Otherwise: optional import of the Lichess `chess-openings` dataset (github.com/lichess-org/chess-openings, TSV files a.tsv..e.tsv, ~3,500 lines) into a `openings` table `(eco, name, pgn_prefix)`; match the game's move sequence against the longest prefix. If neither → `opening_name="Unknown"`, `eco_code=NULL`. Never block analysis on this.

### 4.5 Critical moment detection

- A ply is a candidate if `cp_loss ≥ CRITICAL_CP_THRESHOLD` (**default 100**) OR `missed_mate`.
- **Non-max suppression:** among candidates within 3 plies of each other, keep only the one with the largest `cp_loss`. (Prevents a slow collapse from spamming the moment list.)
- Skip candidates where the position was already totally lost before the move: if `s*W_i ≤ -800` (mover already losing ≥ 8 pawns) AND `cp_loss < 300`, drop — piling on after the game is decided is noise. Reversal exception: keep if the move swung the game (|W_i| and |W_{i+1}| on opposite sides of ±300).
- Store all surviving moments (expected 2–6 per game; hard cap: keep the top 8 by cp_loss).
- Display: the "Key moments in this game" section shows top 5 by cp_loss in chronological order; Documentary Mode pauses at all stored moments.

### 4.6 Moment classification (`moment_type`)

Priority order — first match wins:

1. **tactical** — any of these apply: `missed_mate`; or a forcing-geometry tag fired for this moment (fork/pin/skewer/discovered attack/back-rank weakness/hanging piece) — see §4.7 for how each is detected either as *missed opportunity* (best move had it) or *punishment* (played move conceded it).
2. **time_pressure** — no tactic above AND `clock_seconds` is present AND `< TIME_PRESSURE_SECONDS` (default **180**). Set `under_time_pressure=true` as well (a tactical error made under time pressure keeps type `tactical` and also carries the tag — the UI shows a small clock badge).
3. **opening** — phase is `opening` and the move is the first divergence from the opening book / a development-lag error.
4. **strategic** — everything else (positional drift, pawn structure, piece activity).

### 4.7 Concept tagger (rule-based — this is the product's brain)

**Principles:**

- Precision over recall. A false tag poisons the weakness profile; a missed tag costs little. When a detector is unsure → do not tag.
- Each tag = one small function `detectX(posBefore, movePlayed, posAfter, engineBest) []string` in `internal/analysis/tags.go` with its own unit tests (positive + negative fixture). One file `tags.go` may import a shared tiny SEE helper (`see.go`).
- Two application modes, both used at a critical moment:
  - **missed** — the best move (or its immediate idea) exploits tag X; the played move doesn't.
  - **conceded** — the played move allows the opponent tag X. (Opponent's next-best reply demonstrates it.)
- Implement a simple **SEE** (static exchange evaluation) helper — needed by several detectors. Approximate SEE is fine (swap lists on one square); it only feeds heuristics. 40 lines + tests.
- `primary_tag` = highest-priority tag on the moment; `concept_tags` = all tags. Priority order (tunable):
  `missed mate > hanging piece > fork > pin > skewer > discovered attack > back rank weakness > king safety > outpost > pawns: isolated > pawns: doubled > pawns: backward > trapped piece > rook activation > tempo loss > development lag > time pressure`

**Tag table:**

| Tag | Family | Fires when (sketch) |
|---|---|---|
| `missed mate` | tactical | `missed_mate` flag (§4.3) |
| `hanging piece` | tactical | after the played move, SEE ≥ +100 for the opponent on any capture; or an undefended piece of the mover is attacked. In missed mode: best move won material via a hanging enemy piece |
| `fork` | tactical | a move (best = missed; opponent reply = conceded) attacks ≥ 2 enemy pieces each worth ≥ 3, or king + piece worth ≥ 5; forking piece not profitably capturable (SEE ≤ 0) |
| `pin` | tactical | slider move creates a line where the first enemy piece shields a higher-value piece or the king behind it (no blockers between); tag especially when the pinned piece is attacked again (SEE win) |
| `skewer` | tactical | same geometry reversed: attack on higher-value piece whose escape exposes a lower-value piece behind; tag when it wins material |
| `discovered attack` | tactical | mover's piece moved off a line between a friendly slider (or queen) and an enemy piece/king; the new attack must hit a piece ≥ 3 or mate threat |
| `back rank weakness` | tactical | enemy king on home rank with all escape squares blocked by own pieces (usually pawns) AND a heavy piece/queen attack on the back rank wins material or mates (SEE/one-move check) |
| `king safety` | positional | middlegame: mover's king (castled or not) has a damaged pawn shield (≤1 shield pawn of the 3 in front) or ≥2 open/semi-open lines toward it, and the played move did not address it while best move did |
| `outpost` | positional | square in opponent's half, not attackable by enemy pawns (static pawn-attack map), defended by own pawn, occupiable by N/B; tag when best move was N/B→that square (missed) or opponent established one |
| `pawns: isolated` | positional | a pawn with no friendly pawns on adjacent files; tag when the played move creates/fixes one (conceded) or best move won/crippled one (missed) |
| `pawns: doubled` | positional | two friendly pawns same file (esp. doubled + isolated); same missed/conceded pattern |
| `pawns: backward` | positional | pawn behind its neighbors on a half-open file whose advance square is controlled by an enemy pawn |
| `trapped piece` | positional | mover's moved piece ends with 0 safe moves (every legal move lands on a square where SEE ≥ 0 for the opponent) — approximate: count enemy-controlled destination squares |
| `rook activation` | positional | mover has a rook on a pawn-locked file while an open/semi-open file exists unclaimed; best move was R to the open file (missed) or the played move left the rook passive (conceded) |
| `tempo loss` | opening | opening phase AND the same piece is moved twice (mover still has ≥2 undeveloped minor pieces on home squares) |
| `development lag` | opening | at `opening_end`, mover has ≥2 more undeveloped minor pieces (on home squares) than the opponent |
| `time pressure` | context | clock < 180 s at the moment — modifier on any moment; also standalone when type falls back to `time_pressure` |
| `opposite-color bishops` | pattern | game-level (endgame): both sides have ≥1 bishop, all bishops of both sides on different-colored squares |
| `bishop pair` | pattern | game-level: a side retains both bishops into middlegame/endgame |

Implementation note: the last two are **game-level pattern tags** (computed once per game in step 4.4/4.5, written to the moments they most relate to if any, AND stored as game attributes for the dashboard patterns). Keep them simple; they feed the dashboard, not the narrative.

**Moment titles** (deterministic templates — no LLM):

| Case | Template | Example |
|---|---|---|
| missed mate | `Missed mate in {N}!` | "Missed mate in 2!" |
| tactical + hanging | `{playedSan} drops a {piece}` | "Nf6 drops the bishop" |
| tactical + fork | `Missed {bestSan}!` | "Missed Nxd5!" |
| tactical (other) | `Missed {bestSan}!` | "Missed Rd1!" |
| opening | `Leaving the book: {playedSan}` | — |
| time pressure | `Blunder under time pressure` | — |
| strategic | `{TagLabel}: {playedSan}` | "Rook activation: Ra1" |
| fallback | `Error on move {N}` | — |

**Moment explanations** (deterministic template, no LLM):

> `You played {playedSan}. {bestSan} was stronger — {tagOneLiner}. Estimated cost: {cp_loss/100:.1f} pawns.`

`tagOneLiner` = short human string per tag (e.g. fork → "your knight could have attacked the king and rook at the same time"). Maintain one map in `constants.go`.

### 4.8 Accuracy

Per-move accuracy using the published Lichess-style formulas (⚑ VERIFY the constants during implementation against Lichess's public accuracy write-up; fallback formula below if you can't confirm):

```
win_pct(cp)   = 50 + 50 * (2 / (1 + exp(-0.00368208 * cp)) - 1)     # cp from mover's perspective, clamped ±1500
move_accuracy = clamp(103.1668 * exp(-0.04354 * (win_before - win_after)) - 3.1669, 0, 100)
```

- `win_before` = `win_pct(s * W_i)` (best play from the position), `win_after` = `win_pct(s * W_{i+1})`.
- Store per move; **game accuracy** = mean of the user's move accuracies; **phase accuracies** = means of user moves per phase. Store all four on `games` (`user_accuracy`, `acc_opening`, `acc_middlegame`, `acc_endgame`) for cheap dashboard reads.
- FALLBACK (if constants unverifiable): `move_accuracy = clamp(100 - cp_loss/10, 0, 100)`.

### 4.9 Narrative generation (the only LLM call)

Triggered after analysis completes, one call per game. The LLM **never sees raw moves or FENs** — only the structured summary. Input budget ~800–1500 tokens; output ~350–600 tokens.

**Structured user message (exact format):**

```
GAME SUMMARY
Opening: Italian Game (C50) | 41 moves | time control 600+5 | blitz
Player: alice (White, 1452) vs. bob (Black, 1498)
Result: alice LOST by resignation
Final phase eval: losing for the player (about -2.5).

OPENING (moves 1-12): eval stayed within ±0.3. No critical moments.

MIDDLEGAME (moves 13-30): 2 critical moments.
- Move 18 (player): played Nf6. Best was Nd5 — a knight outpost the player missed.
  Eval before: +0.6 for the player. Eval after: -0.2. Loss: 0.8 pawns. Tags: outpost.
- Move 23 (player): played Nf6. Best was Rfe1. The played move walked into a bishop pin
  on the f-file and left a bishop hanging on c4. Eval before: +0.4 for the player.
  Eval after: -1.8. Loss: 2.2 pawns. Tags: pin, hanging piece.

ENDGAME (moves 31-41): 1 critical moment.
- Move 31 (player): played Ra1. The rook stayed passive on a closed file under time
  pressure (<3 min). Best was Rc8, activating on the open file. Loss: 0.4 pawns.
  Tags: rook activation, time pressure.

Concept definitions for the tags above:
outpost — a safe square in the opponent's half where a piece can't be attacked by pawns.
pin — a piece is attacked but can't move without exposing a more valuable piece behind it.
hanging piece — an undefended piece that can be captured.
rook activation — getting rooks onto open files where they have scope.
time pressure — playing with less than 3 minutes on the clock.
```

**System prompt (verbatim, version 1):**

```
You are a chess coach writing a post-game debrief for a club-level player
(rated around 1500). You are given a structured summary of the game. Write a
3-paragraph narrative explaining how and why the game was won or lost, from
the perspective of the review-requesting player.

Paragraph 1: the opening and how the middlegame position was reached.
Paragraph 2: the turning point(s) — explain what went wrong or right
CONCEPTUALLY (e.g. outpost, pin, rook activity), not just "he blundered".
Paragraph 3: how the endgame was played and the final verdict.

Rules:
- Be specific: refer to move numbers and concrete concepts from the summary.
- Talk in pawns, never centipawns or engine terms ("about half a pawn better").
- No generic clichés ("chess is a game of mistakes"), no opening theory dumps.
- Address the player as "you". Warm, direct, honest — like a good club coach.
- Maximum 120 words per paragraph. Plain text only, 3 paragraphs separated by
  blank lines, no headings, no lists, no markdown.
```

**Call details:** `POST https://api.anthropic.com/v1/messages`, headers `x-api-key: $ANTHROPIC_API_KEY`, `anthropic-version: 2023-06-01`, `content-type: application/json`; body: `{model: $ANTHROPIC_MODEL, max_tokens: 700, temperature: 0.4, system: <above>, messages: [{role:"user", content: <summary>}]}`. `ANTHROPIC_MODEL` default: latest Sonnet id ⚑ VERIFY at docs.anthropic.com (aliases like `claude-sonnet-latest` are acceptable); never hardcode a versioned id.

**Storage:** `game_narratives(game_id, narrative, model, prompt_version=2, input_tokens, output_tokens)`. On failure: retry twice; if it still fails, the game is still `done` — the review page shows "Narrative unavailable — retry" (button re-enqueues `narrative_game`). Generation is grounded (§4.9.1): a narrative that fails its fact check twice is not stored at all. **Rate limit:** regenerate endpoint max 1/day/game/user.

### 4.9.1 Never trust the model: verification, repair, fallback

Every generated sentence is checked against the game before it is stored:

- **Facts ledger.** `narrative.FactsForGame` extracts the allowed vocabulary from the data itself: all played and engine-best SANs, the squares those moves involve, and every number appearing in the prompt.
- **Verify.** Every SAN-shaped token in the output must be a move that exists in this game; every "move N" must be inside the game; pawn and percent claims must match a number from the engine data (integers tolerate rounding ±0.5, decimals ±0.2).
- **Repair once.** Violations are quoted back ("“Qh5” is not a move from this game") and the model rewrites its answer. A failed debrief is dropped — nothing is stored, the review shows its unavailable state; an unsupported story is worse than no story. A failed commentary entry falls back to the deterministic story, so the documentary never shows unverified text.
- **The deterministic floor.** `analysis.MomentCommentary` builds the story of a moment from evals + tags + clock alone (what was played, the theme, where the game went from there). The API fills it on read whenever no verified commentary is stored, so every moment has an honest story with or without an LLM.

### 4.10 Failure handling & re-analysis

- Stockfish missing at startup → worker refuses to start with a clear log line; API returns `analysis_status='failed'` on new jobs with an admin-visible error.
- Re-analysis (after tuning constants): `cmd/admin reanalyze-all` (or per game) deletes `move_evals`, `critical_moments`, `game_narratives` for the game, sets `analysis_status='pending'`, re-enqueues. MUST exist — the constants WILL be tuned.
- All job failures are visible in the `jobs` table with `error` text; no silent failures.

---

## 5. Feature specs (user-facing)

### 5.1 Auth, onboarding & settings

- Register: email + password (≥8 chars, bcrypt cost 12). Login sets an httpOnly, `SameSite=Lax`, `Secure` (prod) cookie `session` containing a JWT (HS256, `JWT_SECRET`, 7-day expiry). Logout clears it.
- No email verification, no password reset in v1 (admin CLI can reset). Put a note on the register page: "Use a real email — this MVP has no password reset yet."
- Onboarding (first login), 2 steps: (1) "Connect your chess account": Lichess and/or chess.com username fields; (2) "We'll analyze your last 50 games in the background — usually within an hour." → triggers import.
- Settings page: usernames + re-sync buttons; time-class filter checkboxes (bullet/blitz/rapid); profile image upload when no chess-account avatar is available; danger zone: delete account (cascades all data, confirm dialog with typed confirmation).

### 5.2 Dashboard (`/dashboard`) — history & patterns

Layout (top → bottom), mobile-first:

**A. Metric cards** (4 across on desktop, 2×2 on mobile), each with a delta vs. previous 30 days:
- Games analyzed (30 d)
- Win rate (30 d)
- Average accuracy (30 d)
- ELO change (30 d) — from `user_rating` stored per game (first game of window vs. last)

**B. Weakness profile** — the headline feature. Ranked list, top 3 on the dashboard (the full profile lives on `/weaknesses`):

```
1. 🥇 Pin                     +38 est. ELO    [Train]
   You keep allowing piece pins that cost material.
2. 🥈 Rook activation          +31 est. ELO    [Train]
   Your rooks stay on closed files in the middlegame.
```

Computation (SQL over `critical_moments` for the last `WEAKNESS_WINDOW_DAYS` = 90 days):
```
occurrences(tag)  = count of moments where tag ∈ concept_tags (primary_tag counts double)
weighted_loss(tag) = sum(cp_loss * weight)
elo_cost(tag)     = clamp(round(weighted_loss / (games_analyzed * 100.0) * 8), 5, 300)
```
Show only tags with ≥ 3 occurrences. Label it "estimated ELO cost — an approximation". All constants tunable.

**C. Accuracy by phase** — 3 cards (Opening/Middlegame/Endgame): mean of `acc_opening/…` over the window, progress bar, color: green >75, amber 60–75, red <60. Plus one-line insight text like "Your endgame is 12 points below your middlegame."

**D. Pattern spotlight deck** — up to 8 auto-detected cross-game insights, all returned by the API in deterministic order (strongest, best-supported first) and shown **one card at a time**: arrows and a progress rail swap the card, so the dashboard never becomes a wall of analysis. Card shape: headline, one finding paragraph, optional stat chips (only when the numbers are honest), optional "How to work on it" (only when there is something concrete to say) and an optional train CTA. The subtlest patterns carry neither stats nor a drill — they are described, nothing more. Deliberately the complex layer: the simple, fixable stuff belongs to the weakness profile next to it. Detectors (each requires minimum samples; skip if none qualify):

| Detector | Condition | Message sketch |
|---|---|---|
| conversion | reached ≥ +2.5 after move 10 in ≥4 games, lost ≥2 of them | "Winning positions keep slipping through your fingers." + the concept that leaks it |
| phase_drop | a phase's accuracy ≥8 points below the best phase | "Your endgame is where the points leak." |
| time_pressure_drop | accuracy under `TIME_PRESSURE_SECONDS` ≥8 pts below overall, ≥20 moves | "The clock is beating you: 61% vs 78%." |
| opening_leak | an opening with ≥5 games scoring ≥15 pts below the overall win rate | "The Philidor Defence is costing you games." |
| color_bias | White vs Black win rate, ≥5 games each, difference ≥15 pts | "You play two different games: 64% vs 41%." |
| late_move_drop | accuracy before/after ply 30, ≥80 moves each side, drop ≥7 pts | "Your accuracy fades in the second half." |
| danger_window | ≥12 moments and ≥45% of them in one 10-move band | "Your games have a danger window — mistakes cluster in moves 21–30." (no stats shown) |
| capture_reflex | ≥5 captures with ≥2-pawn loss and captures average ≥0.4 pawns more expensive than other moves | "You go wrong when you take." |
| piece_blind_spot | ≥8 moments ≥2 pawns, one piece type in ≥40% of them | "Your knight keeps getting you in trouble." |
| early_deficit | ≥4 losses sitting ≤ −0.7 pawns at move 10 | "Your losses are decided early." |
| bishop_pair_bias | ≥5 games with/without the bishop pair, win-rate swing ≥15 pts | "Bishops swing your results." |

**E. Game history table** — paginated (20/page), columns: date, opponent (+rating), color, result badge, opening, accuracy, primary weakness tag, "Review" link. Sortable by date and accuracy. (This is the same table used on `/games`.)

### 5.3 Game review (`/games/:id`)

Desktop: two columns — board (sticky left, ~55%) + analysis column (right). Mobile: single column, board on top, sticky in viewport while stepping.

Layout top → bottom in the analysis column:

1. **Header:** `alice (1452) vs bob (1498)` — opening name + ECO (muted) — date, moves, time control — result badge (Won/Lost/Draw).
2. **Game diagnosis card:** the narrative — first paragraph visible, the rest behind a "Read more" toggle so the eval curve stays in view; header "Game diagnosis"; "regenerate" small link (rate-limited).
3. **Eval curve** (`<EvalCurve/>`): SVG line chart; X = move number; Y = eval **from the user's perspective** (positive = good for user), clamped ±10 pawns; zero = dashed line; phase bands as tinted background regions (opening green, middlegame amber, endgame red); critical moments as colored dots (red = tactical, orange = strategic, blue = time_pressure); dot click → jump board to that ply. Drag/click to scrub the board.
4. **Key moments in this game** — one `<MomentCard/>` each (max 5, by cp_loss, shown chronologically):
   - `Move 23 · you played Nf6` + type badge
   - Title: "Missed Nxd5!"
   - Explanation (2 sentences, from templates)
   - Concept pills (clickable → `/train?concept=pins`)
   - "Show on board" → jumps the board to that ply with the best move shown as an arrow overlay (green arrow = best move; red highlight = played move).
5. **Interactive board** (`<BoardView/>`): `react-chessboard` + `chess.js`; step controls (⏮ ◀ ▶ ⏭), move list (two per row, N. white black), critical plies highlighted in the list and dots; click a move in the list to jump; keyboard ←/→.
6. **Eval bar** (`<EvalBar/>`) beside every board: vertical bar filling from the bottom (the colour at the bottom of the board) by White win probability, score label underneath from the bottom player's view (`+1.4`, `-M3`). Mainline plies use the stored `eval_white_after`; while exploring it shows the live engine verdict (`…` while pending). The "Eval curve" header reads the eval of the *displayed* position.
7. **Move-quality badge on the moved piece**: the destination square of the move that just played carries the chess-annotation glyph derived from its cp loss — `??` blunder (≥300), `?` mistake (≥100, the critical-moment bar), `?!` inaccuracy (≥50), `★` best (0), `✓` good. A badge always describes the last move actually on the displayed board: it appears as each move plays (review stepping, documentary playback) and on explored moves with their live cp loss — never on a move that is only queued up or previewed.
8. **Line explorer**: drag or click any piece to branch off the game — every legal move is playable, subsequent moves extend the line, and each explored position is scored by the engine (`GET /api/engine/eval?fen=…`). The line is annotated with its SAN sequence and per-move badges; ← pops the last move, **Esc** or **Back to game** returns to the game at the branch point. Any cursor navigation (step buttons, scrubber, move list, curve, previews) also exits exploration.

**Analysis pending state:** if `analysis_status ∈ {pending, running}` → show progress card ("Analyzing… queued position 34/76") polling every 5 s (GET every 5 s while visible; TanStack Query `refetchInterval`). Failed → retry button.

### 5.4 Documentary mode (`/games/:id/documentary`)

Full-screen guided replay — the signature feature. Same data as review, different presentation.

**Behavior:**
- Move animation at `1.2 s/move` (speed control 0.5× / 1× / 2×).
- Progress bar (drag to scrub any ply).
- Desktop layout: board column (left) + story column (right). The board scales to fill its half — capped by the column height minus the move caption so nothing clips — and stays vertically centered; the caption and banners match the board's width. Mobile: board on top, story stacked below.
- Narration appears progressively under the board: the narrative split into sentences, each sentence revealed when playback reaches the phase it describes (sentence→phase mapping = segment by paragraph: P1↔opening end, P2↔first critical moment, P3↔endgame start).
- **At a critical moment ply:** playback pauses; the involved squares pulse (highlight class); a panel slides in from the right (desktop) / up from the bottom (mobile):
  - `Critical moment — Move 23` + type badge
  - **Commentary** — the moment's story (§4.9.1): a fact-checked LLM rendition when one exists, otherwise the deterministic text the API fills in. Rendered **only here**: the review page stays a summary. Implicit moral, never a lecture.
  - What happened (1 sentence) / What to play instead (1 sentence + **green arrow overlay of the best move** on the board)
  - Concept pills (clickable)
  - Buttons: **Continue** (resume playback) and **Train this** (→ `/train?concept=X`)
- End screen: summary list of all moments + "See your weakness profile" button (→ dashboard).
- Controls bar: pause/resume, scrubber, speed, "skip to next moment" (⏭), exit (×).
- The board carries the eval bar and moves the quality badge onto the piece that just moved (both shared with the review — §5.3).
- Picking up a piece pauses playback and opens the line explorer (§5.3 item 8); leaving the explore line returns to the game at the branch point.
- Preview before starting: "Watch documentary — 4 min" button on the review page.

**Implementation:** pure frontend state machine (`useDocumentary(evals, moments)`): `playing → paused_at_moment → playing → … → ended`. Precompute a per-ply timeline: `{fen, sentence?, moment?}` from the existing API payload. No new backend endpoints.

### 5.5 Training (`/train`)

Entry points: dashboard weakness "Train" buttons; concept pills anywhere (`/train?concept=pins`); moment "Train this".

**Queue generation** (backend) — see §9.6 for the puzzle source & theme mapping:
- `GET /api/train/queue?concept=<tag>&count=10`
- Select puzzles: `themes @> ARRAY(mapped theme)` AND rating within user rating ± 200 (user rating = latest `user_rating` from games, or 1500 fallback); if <10 results → widen to ±400 → then drop the rating band.
- If concept = `mixed`: weighted mix of the user's top-3 weaknesses (4/4/2).
- Return 10 puzzles, shuffled within the band. Server pre-applies the puzzle's setup move (see §9.6) and returns positions ready for the user to move.

**Puzzle UI** (`<PuzzleBoard/>`):
- Position + "Find the best move" (side to move shown). Click-source then click-destination (drag also works).
- Correct → green flash, **opponent's reply auto-plays** (600 ms), continue until the solution line is exhausted → success panel: "Solved!" + concept tags + one-line concept explanation + "This appeared in your game vs bob on move 23 →" link (SHOULD: link to the user's most recent moment with that primary tag; hide if none).
- Wrong → red flash, allow retry; second wrong → "Show solution" (replays the line).
- Failed/correct state recorded (`POST /api/train/attempt`).
- Progress bar "3/10".
- **Session panel** (desktop: beside the board; mobile: stacked below): live state line (your move / one more try / solved / solution shown / out of retries), progress dots with the solved count, the provenance line ("Curated puzzles, filtered near your rating." / "Straight from your games — the exact moments you misplayed."), and an "About <concept>" card with the concept one-liner and the user's record for that concept (solve rate, solved / attempted). Board: up to 620px square inside a ~700px card, centered with the panel.
- The board carries the eval bar like every other board (§5.3): the live engine verdict of the puzzle position, updating as the solution plays out.
- **Session summary:** solve rate, concepts practiced, vs. previous session on the same concepts ("Pin: 60% → 70%").

**Progress tracking** (`/train/progress` or a dashboard section):
- Per concept: solve rate over time (last 4 weeks), trend arrow, counts. Displayed on the dashboard weakness list as e.g. "Pin: 70% solve rate, improving".

### 5.6 Empty & error states (must be designed, not an afterthought)

- No games yet → dashboard shows a friendly "Connect your account" hero card.
- Games pending analysis → per-row spinner + auto-refresh.
- Narrative missing → card with retry.
- Puzzle DB not imported yet → banner "Puzzle database not installed — run scripts/import_puzzles.sh" (dev) / contact note (prod).
- All API errors → toast with message + retry affordance; never a white screen.

---

## 6. Database schema

PostgreSQL 16. Apply in order via `make migrate` (simple runner: reads `migrations/*.sql` in order, records applied names in `schema_migrations`). `gen_random_uuid()` is built-in (pgcrypto not required on PG≥13).

```sql
-- 0001_core.sql
CREATE TABLE users (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email               TEXT UNIQUE NOT NULL,
  password_hash       TEXT NOT NULL,
  lichess_username    TEXT,
  chess_com_username  TEXT,
  profile_image_url   TEXT,
  profile_image_source TEXT CHECK (profile_image_source IN ('lichess', 'chess_com')),
  custom_profile_image BYTEA,
  custom_profile_image_mime TEXT,
  has_custom_profile_image BOOLEAN NOT NULL DEFAULT false,
  time_classes        TEXT[] NOT NULL DEFAULT '{blitz,rapid}',
  last_lichess_sync   TIMESTAMPTZ,
  last_chesscom_sync  TIMESTAMPTZ,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE games (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source            TEXT NOT NULL CHECK (source IN ('lichess','chess_com','manual')),
  external_id       TEXT,
  pgn               TEXT NOT NULL,
  result            TEXT CHECK (result IN ('win','loss','draw')),
  player_color      TEXT CHECK (player_color IN ('white','black')),
  opponent_username TEXT,
  user_rating       INT,
  opponent_rating   INT,
  time_class        TEXT,                     -- bullet|blitz|rapid|daily|unknown
  time_control      TEXT,
  opening_name      TEXT,
  eco_code          TEXT,
  num_moves         INT,
  played_at         TIMESTAMPTZ,
  analysis_status   TEXT NOT NULL DEFAULT 'pending'
      CHECK (analysis_status IN ('pending','running','done','failed','skipped')),
  analysis_error    TEXT,
  user_accuracy     NUMERIC(5,2),
  acc_opening       NUMERIC(5,2),
  acc_middlegame    NUMERIC(5,2),
  acc_endgame       NUMERIC(5,2),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, source, external_id)
);
CREATE INDEX idx_games_user_played  ON games (user_id, played_at DESC);
CREATE INDEX idx_games_queue        ON games (analysis_status)
  WHERE analysis_status IN ('pending','running');

CREATE TABLE move_evals (
  id                BIGSERIAL PRIMARY KEY,
  game_id           UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  ply               INT NOT NULL,             -- 0-based: ply 0 = White's 1st move
  move_number       INT NOT NULL,             -- 1-based
  side              TEXT NOT NULL CHECK (side IN ('white','black')),
  fen_before        TEXT NOT NULL,
  move_uci          TEXT NOT NULL,
  move_san          TEXT,
  best_move_uci     TEXT,
  best_move_san     TEXT,
  eval_white_before INT,                      -- cp, White POV; mate = ±(10000-10N)
  eval_white_after  INT,
  cp_loss           INT,                      -- mover POV, clamped ≥ 0
  phase             TEXT CHECK (phase IN ('opening','middlegame','endgame')),
  clock_seconds     INT,                      -- NULL when not in PGN
  accuracy          NUMERIC(5,2),
  UNIQUE (game_id, ply)
);

CREATE TABLE critical_moments (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  game_id          UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  ply              INT NOT NULL,
  move_number      INT NOT NULL,
  side             TEXT NOT NULL CHECK (side IN ('white','black')),
  played_move_uci  TEXT NOT NULL,
  played_move_san  TEXT,
  best_move_uci    TEXT,
  best_move_san    TEXT,
  cp_loss          INT NOT NULL,
  moment_type      TEXT NOT NULL CHECK (moment_type IN ('tactical','strategic','opening','time_pressure')),
  primary_tag      TEXT,
  concept_tags     TEXT[] NOT NULL DEFAULT '{}',
  under_time_pressure BOOLEAN NOT NULL DEFAULT false,
  clock_seconds    INT,
  title            TEXT NOT NULL,
  explanation      TEXT NOT NULL,
  commentary       TEXT, -- documentary story; filled by the narrative job or on read
  UNIQUE (game_id, ply)
);
CREATE INDEX idx_moments_game ON critical_moments (game_id, ply);

CREATE TABLE game_narratives (
  game_id        UUID PRIMARY KEY REFERENCES games(id) ON DELETE CASCADE,
  narrative      TEXT NOT NULL,
  model          TEXT,
  prompt_version INT NOT NULL DEFAULT 1,
  input_tokens   INT,
  output_tokens  INT,
  generated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 0002_jobs.sql
CREATE TABLE jobs (
  id           BIGSERIAL PRIMARY KEY,
  type         TEXT NOT NULL CHECK (type IN ('ingest_lichess','ingest_chesscom','analyze_game','narrative_game')),
  payload      JSONB NOT NULL DEFAULT '{}',
  status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','running','done','failed')),
  attempts     INT NOT NULL DEFAULT 0,
  max_attempts INT NOT NULL DEFAULT 3,
  error        TEXT,
  run_after    TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  started_at   TIMESTAMPTZ,
  finished_at  TIMESTAMPTZ
);
CREATE INDEX idx_jobs_ready ON jobs (run_after) WHERE status = 'pending';

-- 0003_training.sql
CREATE TABLE puzzles (
  id               TEXT PRIMARY KEY,          -- Lichess puzzle id
  fen              TEXT NOT NULL,
  moves            TEXT NOT NULL,             -- space-separated UCI (see §9.6)
  rating           INT NOT NULL,
  rating_deviation INT,
  popularity       INT,
  nb_plays         INT,
  themes           TEXT[] NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_puzzles_themes ON puzzles USING GIN (themes);
CREATE INDEX idx_puzzles_rating ON puzzles (rating);

CREATE TABLE puzzle_attempts (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  puzzle_id    TEXT NOT NULL REFERENCES puzzles(id) ON DELETE CASCADE,
  concept      TEXT NOT NULL,                 -- the concept the user was training
  solved       BOOLEAN NOT NULL,
  attempted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_attempts_user_concept ON puzzle_attempts (user_id, concept, attempted_at DESC);

-- 0004_openings.sql (optional, §4.4a)
CREATE TABLE openings (
  id          SERIAL PRIMARY KEY,
  eco         TEXT NOT NULL,
  name        TEXT NOT NULL,
  pgn_prefix  TEXT NOT NULL                   -- SAN move prefix, e.g. "1. e4 e5 2. Nf3"
);
CREATE INDEX idx_openings_prefix ON openings (pgn_prefix);

CREATE TABLE schema_migrations (
  name       TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## 7. API reference

**Conventions**

- All endpoints under `/api`. JSON in/out, except PGN upload (also accepts multipart).
- Auth: `session` httpOnly cookie (JWT). All endpoints except `/api/auth/*` require it → `401 {"error":"unauthorized"}`.
- Errors: non-2xx always `{"error": "<human readable>"}` (plus optional `"detail"` in dev).
- Pagination: `?page=1&per_page=20` → `{"items":[...], "total": N, "page": 1, "per_page": 20}`.
- Ownership: every game/moment/puzzle-attempt query is scoped to the session user; a non-owner gets `404` (never 403 — don't leak existence).

**Endpoints**

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/auth/register` | `{email,password}` → sets cookie, `201` |
| POST | `/api/auth/login` | `{email,password}` → sets cookie, `200` |
| POST | `/api/auth/logout` | clears cookie |
| GET | `/api/user/me` | profile + usernames + time_classes + profile image |
| PATCH | `/api/user/me` | update usernames / time_classes; changing a username enqueues a sync |
| GET | `/api/user/me/profile-image` | authenticated custom profile image |
| PUT | `/api/user/me/profile-image` | upload PNG/JPEG/GIF/WebP profile image (5 MB max) |
| DELETE | `/api/user/me/profile-image` | remove custom image and fall back to the first synced account avatar |
| DELETE | `/api/user/me` | delete account + all data (confirm string required) |
| POST | `/api/games/import` | `{source:"lichess"\|"chess_com", username?, older?}` → `202 {queued:true}` |
| POST | `/api/games/upload` | PGN file or `{pgn}` → `201 {imported: N, game_ids:[...]}` |
| GET | `/api/games` | paginated list; filters `result`, `status`, `sort=date_desc\|date_asc\|accuracy_desc` |
| GET | `/api/games/:id` | full review payload (see below) |
| POST | `/api/games/:id/retry` | re-enqueue analysis (if failed) |
| POST | `/api/games/:id/regenerate-narrative` | rate-limited 1/day |
| GET | `/api/dashboard?window=30d` | stats + weakness profile + phase accuracy + pattern deck; window accepts `30d`, `90d`, or `all` |
| GET | `/api/weaknesses` | full weakness profile: every tag with cost + one example moment |
| GET | `/api/weaknesses/:tag/moments` | paginated (`limit`, `offset`) moments behind one weakness |
| GET | `/api/train/queue?concept=pins&count=10&source=db\|moments` | puzzle session (`moments` = the user's own positions) |
| POST | `/api/train/attempt` | `{puzzle_id, concept, solved}` → `204` |
| GET | `/api/train/progress` | solve rate per concept + trend |
| GET | `/api/engine/eval?fen=<fen>` | shallow Stockfish verdict for one position (board explorer + eval bar); `503` when no engine |
| GET | `/healthz` | `200 {"ok":true}` + engine + db status |

**`GET /api/games/:id` response contract** (the frontend builds everything from this):

```json
{
  "game": {
    "id": "…", "source": "lichess", "result": "loss",
    "player_color": "white", "opponent_username": "bob",
    "user_rating": 1452, "opponent_rating": 1498,
    "opening_name": "Italian Game", "eco_code": "C50",
    "time_class": "blitz", "time_control": "600+5",
    "played_at": "2026-10-12T18:22:00Z", "num_moves": 41,
    "analysis_status": "done", "user_accuracy": 74.2,
    "acc_opening": 91.0, "acc_middlegame": 68.4, "acc_endgame": 63.1
  },
  "narrative": { "text": "…3 paragraphs…", "generated_at": "…" },
  "evals": [
    { "ply": 0, "move_san": "e4", "side": "white", "eval_white": 25,
      "eval_white_after": 30, "cp_loss": 0, "phase": "opening",
      "accuracy": 97.1, "clock_seconds": 600 }
  ],
  "moments": [
    { "ply": 35, "move_number": 18, "side": "black",
      "played_move_san": "Nf6", "best_move_san": "Nd5", "best_move_uci": "c3d5",
      "cp_loss": 180, "moment_type": "tactical", "primary_tag": "fork",
      "concept_tags": ["fork","hanging piece"], "under_time_pressure": false,
      "clock_seconds": 245, "title": "Missed Nd5!",
      "explanation": "You played Nf6. Nd5 was stronger — … Cost: 1.8 pawns.",
      "commentary": "Move 18: you played Nf6, and the evaluation went from +0.4 to -1.5. …" }
  ]
}
```

**`GET /api/engine/eval` response contract** (board explorer + eval bar):

```json
{ "fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  "eval_white": 40, "best_uci": "e2e4" }
```

`eval_white` uses the same encoding as `move_evals` (centipawns, White POV, mate as `±(10000 - 10N)`). Evaluations run on a small, shallow pool (`STOCKFISH_EVAL_POOL_SIZE` × `STOCKFISH_EVAL_DEPTH`, defaults 1 × 14) so explorer clicks never queue behind deep analysis; `503 {"error":"engine unavailable"}` when Stockfish is not installed.

**`GET /api/dashboard` response contract:**

`window` accepts `30d`, `90d`, or `all`. For `all`, comparison delta fields are `null` because there is no previous all-time period.

```json
{
  "window_days": 30,
  "stats": {
    "games_analyzed": 42, "games_delta": 12,
    "win_rate": 52.4, "win_rate_delta": 3.1,
    "avg_accuracy": 74.2, "accuracy_delta": 2.0,
    "elo_change": 38
  },
  "weaknesses": [
    { "rank": 1, "tag": "pin", "label": "Pin", "description": "Allowing pins that cost material",
      "elo_cost": 38, "occurrences": 9, "train_theme": "pin",
      "example": { "game_id": "…", "opponent": "bob", "result": "loss", "player_color": "black",
                   "played_at": "…", "ply": 31, "move_number": 16, "side": "black",
                   "played_move_san": "axb5", "best_move_san": "Qxe5", "cp_loss": 1000,
                   "phase": "middlegame", "title": "Missed Qxe5!", "explanation": "…",
                   "primary_tag": "fork" } }
  ],
  "phase_accuracy": { "opening": 88.1, "middlegame": 74.0, "endgame": 63.2 },
  "patterns": [
    { "kind": "time_pressure_drop", "headline": "Your accuracy drops under 3 minutes",
      "finding": "78% with time, 61% under 3 minutes. That is a decision gap, not a knowledge gap…",
      "evidence": [ { "label": "Under pressure", "value": "61%" }, { "label": "With time", "value": "78%" } ],
      "action": "…one concrete thing to practise…",
      "cta_concept": "time pressure" },
    { "kind": "danger_window", "headline": "Your games have a danger window",
      "finding": "Your serious mistakes cluster in moves 21–30…" }
  ]
}
```

**`GET /api/weaknesses` response contract** (dashboard sends the same rows, uncapped):

```json
{ "window_days": 90, "weaknesses": [ … same rows as the dashboard's, each with `example` … ] }
```

**`GET /api/weaknesses/:tag/moments?limit=100&offset=0` response contract:**

```json
{ "tag": "fork", "label": "Fork", "description": "…", "total": 152, "items": [ … moment rows (see dashboard example) … ] }
```

**`GET /api/train/queue` response contract:**

```json
{
  "concept": "fork",
  "source": "db",
  "moments_available": 152,
  "puzzles": [
    { "id": "abc123", "fen": "<position AFTER the opponent's setup move — user to move>",
      "solution_uci": ["c3d5","d7d6","d5f6+"], "rating": 1460,
      "themes": ["fork","middlegame"], "user_moves": [0,2] }
  ]
}
```

With `source=moments` the puzzles come from the user's own critical moments (id `moment:<game_id>:<ply>`, one move) and each carries provenance:

```json
{ "id": "moment:…:95", "fen": "…", "solution_uci": ["e7g5"], "rating": 1261,
  "themes": ["fork","king safety"], "user_moves": [0],
  "appeared_in": { "game_id": "…", "opponent": "bob", "result": "loss", "move_number": 48,
                   "ply": 95, "played_move_san": "Qd8", "best_move_san": "Qg5+",
                   "cp_loss": 1000, "title": "Missed Qg5+!" } }
```

(`solution_uci` starts with the USER's first move; `user_moves` indexes which entries the user must play — all even indexes here. Opponent replies auto-play from the list.)

---

## 8. Frontend architecture

**Routes**

```
/                → redirect: logged in ? /dashboard : /login
/login /register
/dashboard
/weaknesses      → full weakness profile
/weaknesses/:tag → every moment behind one weakness
/games           → game history table
/games/:id       → game review (supports ?ply=N deep links)
/games/:id/documentary
/train           → ?concept=<tag> and ?source=db|moments optional
/train/summary   → after a session (client state via route state)
/settings
```

**Key components & props**

```tsx
<BoardView fen={…} interactive orientation={"white"|"black"}
           arrows={[{from:"c3",to:"d5",color:"#22c55e"}]}
           highlightSquares={{ "f6":"rgba(239,68,68,.5)" }}
           onMove={(from,to)=>…} />

<EvalCurve evals={…} moments={…} currentPly={…} userColor={"white"}
           onSeek={(ply)=>…} />

<MomentCard moment={…} onShowOnBoard={…} onTrainConcept={…} />

<ConceptPill tag={"pin"} onClick={…} />           // color per family

<WeaknessList items={…} />                        // dashboard
<PuzzleBoard puzzle={…} onResult={(solved)=>…} />
<ImportProgress />                                // polling states
```

**State/data:** TanStack Query for everything server-owned; query keys `["games"]`, `["game", id]`, `["dashboard"]`, `["trainQueue", concept]`. Poll `["game", id]` every 5 s while `analysis_status != done` and the page is visible. Local UI state only for board stepping/documentary (no global store).

**Board stepping:** parse the game's SANs once client-side with `chess.js` into `fen[0..N]`; the API already returns evals per ply; `currentPly` state drives `<BoardView/>`, `<EvalCurve/>` cursor, move list highlight. Documentary uses the same array plus a timer.

**Mobile-first rules (the founder is on an iPhone — treat this as a hard requirement):**
- Everything usable at 375 px; no horizontal scroll anywhere.
- Tap targets ≥ 44 px; board sizing `min(100vw - 32px, 560px)`.
- Documentary: full-viewport; panels slide from bottom; controls thumb-reachable.
- Test pass on iOS Safari: chessboard drag (touch events), sticky board while scrolling the move list.

**Design language (keep minimal):** dark theme default; accent color for the product; concept pills color-coded by family (tactical = red-ish, positional = amber, opening = blue, time = purple); result badges (green/red/gray). No custom fonts needed — system font stack.

**Brand strings:** everything user-visible that contains the product name comes from `web/src/brand.ts` and one Go `config.BrandName`. Renaming = 2-file change.

---

## 9. External integrations reference

### 9.1 Lichess games API

```bash
curl -H "Accept: application/x-chess-pgn" \
  "https://lichess.org/api/games/user/DrNykterstein?max=5&clocks=true&opening=true&ongoing=false&rated=true"
```

- Response: PGN stream (games separated by blank lines). `since`/`until` take **milliseconds** epoch. ⚑ VERIFY current anonymous rate limits; stay ≤1 req/s.
- The `Site` header in each game is `https://lichess.org/<gameId>` → `external_id` = that ID.

### 9.2 chess.com published-data API

```bash
UA="chessorbit-saas/1.0 (contact@example.com)"
curl -A "$UA" "https://api.chess.com/pub/player/magnuscarlsson/games/archives"
curl -A "$UA" "https://api.chess.com/pub/player/magnuscarlsson/games/2026/10"
```

- Missing/empty `User-Agent` → 403. One archive = one month. `uuid` = `external_id`. Filter `rules=="chess"`.

### 9.3 Stockfish UCI (subprocess)

```
uci → uciok
setoption name Threads value 1
setoption name Hash value 256
isready → readyok
position fen <FEN>
go depth 18
… info depth … score cp 34 … pv e2e4 …
bestmove e2e4 ponder e7e5
```

- Parse the last `info` line before `bestmove` for `score cp|mate`. Concurrency/pooling/timeout rules in §4.2.

### 9.4 Anthropic Messages API

```
POST https://api.anthropic.com/v1/messages
x-api-key: $ANTHROPIC_API_KEY
anthropic-version: 2023-06-01
{ "model": $ANTHROPIC_MODEL, "max_tokens": 700, "temperature": 0.4,
  "system": "...", "messages": [{"role":"user","content":"..."}] }
```

Prompts in §4.9. Store token usage on the narrative row.

### 9.5 Lichess chess-openings dataset (optional, §4.4a)

`https://raw.githubusercontent.com/lichess-org/chess-openings/master/{a,b,c,d,e}.tsv` — columns `eco\tname\tpgn`. Import to `openings`.

### 9.6 Lichess puzzle database (training)

- Download: `https://database.lichess.org/lichess_db_puzzle.csv.zst` (~70 MB compressed; ⚑ VERIFY current URL — if 404, check https://database.lichess.org for the current filename). Query: `wget -q -O puzzles.csv.zst <url> && zstd -d puzzles.csv.zst`.
- CSV columns: `PuzzleId, FEN, Moves, Rating, RatingDeviation, Popularity, NbPlays, Themes, GameUrl, OpeningTags`.
- Import: stream into Postgres with `COPY`; `scripts/import_puzzles.sh --limit N` (N for dev; full import for prod, ~4M rows, takes minutes and ~1–2 GB disk).
- **⚑ VERIFY the Moves/FEN convention with 3 known puzzles before building the UI:** in this database, `FEN` is the position *before* the opponent's setup move, and `Moves[0]` is that opponent setup move; the user's solution starts at `Moves[1]`. **The backend normalizes this**: apply `Moves[0]` to `FEN` → that's the position returned to the client as `fen`, and `solution_uci` = `Moves[1:]`. Write a unit test with 3 real puzzle rows to lock the convention.
- **Theme mapping table** (`internal/training/theme_map.go`) — app tag → Lichess themes (validate against the actual distinct theme values in the imported DB using `scripts/list_puzzle_themes.sh`; adjust if a theme name doesn't exist):

| App concept | Lichess themes |
|---|---|
| fork | `fork` |
| pin | `pin` |
| skewer | `skewer` |
| discovered attack | `discoveredAttack` |
| hanging piece | `hangingPiece` |
| back rank weakness | `backRankMate` |
| missed mate | `mateIn1`, `mateIn2`, `mateIn3` |
| king safety | `kingsideAttack`, `attackingF2F7`, `exposedKing` |
| outpost | `outpost` ⚑ (verify; fallback `knightEndgame`) |
| pawns: isolated | `isolatedPawn` |
| pawns: doubled | `doubledPawns` ⚑ (verify; fallback `pawnEndgame`) |
| rook activation | `rookEndgame` |
| opposite-color bishops | `bishopEndgame` |
| tempo loss / development lag | `opening` |
| time pressure | — (not trainable directly; map queue to `mixed`) |

- Licenses/ToS: Lichess puzzle DB is CC0 (attribute Lichess anyway in the footer); Stockfish is GPL — running it as a subprocess is fine; do not link it. chess.com data © chess.com — use public API politely, cache results, don't scrape.

### 9.7 Nightly scheduler (worker)

Every hour, find users where `last_*_sync` older than 24 h and that have a username → enqueue incremental ingest. One user = at most a few requests/day. Trivial load.

---

## 10. Non-functional requirements

- **Performance:** review page interactive < 1.5 s after data loads; dashboard < 1 s; a 40-move game analyzed ≤ 3 min (depth 18, 2 vCPU); 50-game import ≤ 2.5 h background. Frontend bundle ≤ 500 KB gzip (recharts included) — if over, lazy-load recharts on review pages only.
- **Scale target (design for):** 100 users, 5,000 analyzed games total, 1 worker. All queries indexed for this; no premature optimization.
- **Reliability:** worker crash → systemd restarts; jobs resume (running jobs whose worker died are re-queued after a 10-min staleness check — `started_at` older than 10 min and still `running` → back to `pending`).
- **Security:** bcrypt(12); parameterized SQL everywhere; JWT secret from env; cookie `Secure`+`httpOnly`+`SameSite=Lax`; validate PGN size (1 MB) and username format before URL building; rate-limit `/api/auth/*` (10/min/IP) and `/api/games/import` (5/min/user) with in-memory token buckets.
- **Privacy:** only public game data + email. Account deletion cascades everything. No analytics SDKs in v1 (server logs only). Data never shared across users.
- **Accessibility (baseline):** keyboard-navigable board stepping (←/→), aria-labels on key buttons, contrast ≥ 4.5:1 for text.
- **Observability:** structured logs (JSON) with request id; log every job start/finish/duration/failure; `/healthz` reports db + engine status. Optional: UptimeRobot ping on /healthz.

---

## 11. Explicitly out of scope for v1

- No social features, sharing, comments, leaderboards.
- No opening repertoire trainer/recommendations.
- No real-time/live-game analysis.
- No endgame tablebase.
- No OAuth login, no email sending (verification, reset, notifications).
- No payments/billing.
- No native mobile app (responsive web only).
- No Stockfish cloud API, no multi-engine comparison.
- No "play vs computer" features.
- No public facing API/developer tokens (own API is internal).
- No training from the user's own missed positions yet (that's v2 — see Appendix B; the data will already be there).

---

## 12. Testing strategy

- **Go unit tests (table-driven):**
  - `pgn_test.go`: normalization, clock regex, color/result derivation, variant skip, dedupe hash. Fixtures in `/testdata/pgn/` (include: a Lichess game with clocks, a chess.com game, a headerless movetext PGN, a Chess960 game that must be skipped).
  - `eval_test.go`: score-cp and score-mate parsing, White-perspective normalization, cp-loss math (§4.3) — assert on a hand-built sequence.
  - `phases_test.go`: phase boundaries on 3 fixtures.
  - `tags_test.go`: every detector gets 1 positive + 1 negative fixture (construct positions programmatically; this is the highest-value test suite — false positives here directly damage the product).
  - `accuracy_test.go`: formula values for known cp pairs (e.g. loss of 0 → ~100; blunder pair → expected number ±1).
  - `puzzle_test.go`: the 3 real puzzle rows locking the Moves/FEN convention (§9.6).
  - `narrative_test.go`: prompt builder snapshot (don't call the API in tests).
- **Go integration test (build-tagged `integration`):** stockfish present → analyze a 15-move fixture game at depth 8 → assert phases exist, ≥1 critical moment, cp_loss ≥ 0 everywhere. Skipped in normal runs.
- **No LLM calls in tests.** Mock the Anthropic client behind an interface; the narrative job uses the mock in tests.
- **Frontend:** vitest + testing-library for `<EvalCurve/>` (renders bands + dots), `<PuzzleBoard/>` (correct move advances, wrong flashes), `useDocumentary` state machine (pauses at moment plys, resumes).
- **Golden data:** `make seed` inserts a demo user + 3 pre-analyzed games from committed JSON (no engine needed) so the frontend can be built and demoed without running Stockfish. Keep these fixtures updated when the API contract changes.
- **CI (optional for MVP):** GitHub Actions: `go vet`, `go test ./...`, `npm run build`. Not a blocker.

---

## 13. Deployment & operations

**Server:** Hetzner CX22 (2 vCPU / 4 GB / 40 GB SSD, ~€3.79/mo), Ubuntu 24.04. If builds or the puzzle import OOM on 4 GB, upgrade to CX32 (4 vCPU / 8 GB, ~€6.80/mo) — acceptable.

**Setup checklist:**
1. `apt install postgresql-16 stockfish nginx certbot python3-certbot-nginx zstd ufw`
2. Create DB `chessorbit` + user; `make migrate`.
3. Build Go binaries (`CGO_ENABLED=0`) → `/opt/chessorbit/{api,worker,admin}`; systemd units (below).
4. Build the web app (`npm ci && npm run build`) → serve from `/var/www/chessorbit`.
5. nginx: serve static + `location /api/ { proxy_pass http://127.0.0.1:8080; }` with `client_max_body_size 2m` (PGN uploads).
6. `certbot --nginx -d <domain>`; `ufw allow 22,80,443`.
7. `scripts/import_puzzles.sh` (full import).
8. Cron: `pg_dump` daily, keep 7 dumps in `/var/backups`, rsync to offsite (Backblaze B2 free tier is fine) — `deploy/backup.sh`.

**systemd unit template (`app-api.service`; worker identical with `ExecStart=.../worker`):**

```ini
[Unit]
Description=ChessOrbit API
After=network.target postgresql.service
[Service]
User=chessorbit
EnvironmentFile=/etc/chessorbit/env
ExecStart=/opt/chessorbit/api
Restart=always
RestartSec=3
MemoryMax=512M
[Install]
WantedBy=multi-user.target
```

**Deploy procedure (make deploy):** `git pull && go build ./... && npm ci && npm run build && apply database migrations from /etc/chessorbit/env && systemctl restart app-api app-worker`. Keep it a 60-second operation. Rollback = `git checkout <prev>` + redeploy.

**Monitoring:** `/healthz` + optional UptimeRobot free tier. Log rotation via journald defaults.

---

## 14. Build order — milestones with acceptance criteria

Each milestone is shippable and testable. Do them in order. (M = milestone.)

- **M0 — Scaffold.** Repo layout (§2.3), Go module, config loader + env vars, `/healthz`, migrations runner, docker-compose.dev (Postgres + both binaries), Makefile (`dev`, `migrate`, `seed`, `test`, `build`), README, spec committed as `spec.md`.
  *Done when:* `make dev` starts API+DB; `/healthz` returns ok; `make migrate` applies an empty schema cleanly; `make test` runs green (zero tests OK).
- **M1 — Auth & users.** Register/login/logout, JWT cookie middleware, `GET/PATCH/DELETE /api/user/me`, rate limiting.
  *Done when:* curl flow works; unauthenticated requests get 401; deletion cascades (verified with seed data).
- **M2 — Manual PGN + ingestion.** `POST /api/games/upload`, Lichess + chess.com fetchers, parsing/normalization/dedupe (§3), `GET /api/games` list. Jobs table + worker for ingest jobs.
  *Done when:* uploading the Lichess fixture PGN creates a normalized game row; real Lichess/chess.com usernames import ≥ 10 games; re-import imports 0 (dedupe works).
- **M3 — Engine pipeline.** Stockfish wrapper + pool, per-ply evals, cp-loss, phases, per-move accuracy, `GET /api/games/:id` with evals; `analyze_game` jobs wired to ingest.
  *Done when:* integration test passes (15-move fixture, ≥1 moment candidate at depth 8); a real 40-move game analyzes in ≤ 3 min at depth 18; all cp-loss values ≥ 0; eval curve data sane (no NaN, ±10000 only at mate).
- **M4 — Moments + tagger.** §4.5–4.7: detection, suppression, classification, tags, titles, explanations.
  *Done when:* all tag unit tests pass; on 5 hand-picked real games the moments are the same ones a human would pick (manual review — this is the quality gate; tune thresholds if needed).
- **M5 — Game review UI.** Pages `/games`, `/games/:id`: board stepping, eval curve with bands + dots, moment cards, concept pills, pending/failed states, `make seed` demo data so the UI works without the engine.
  *Done when:* the MVP scenario steps 2–3 work end-to-end in a browser at 375 px width.
- **M6 — Narrative.** §4.9: prompt builder, Anthropic client, `narrative_game` jobs, regenerate endpoint, graceful failure.
  *Done when:* 5 real games produce non-generic 3-paragraph narratives that reference the correct move numbers/concepts (manual review); no raw centipawns in output; failure path shows retry UI.
- **M7 — Documentary mode.** §5.4 full behavior on top of M5 data.
  *Done when:* a game with ≥2 moments pauses at each, best-move arrow shows, Continue/Train work, full-screen mobile UX pass on iOS Safari.
- **M8 — Dashboard.** §5.2: stats, top-3 weakness profile, phase accuracy, pattern spotlight deck (all detectors), history table with sorting.
  *Done when:* numbers validate against hand-computed SQL on seed data; each detector can be forced with craftable seed data and shows a sane sentence; empty state correct for a fresh user.
- **M9 — Training.** Puzzle import script, theme mapping validation, queue endpoint, puzzle UI, attempts, session summary, progress tracking on dashboard.
  *Done when:* puzzle convention test passes (§9.6); 10-puzzle session for "pin" completes with correct/incorrect flows; attempts persist; dashboard shows solve rate.
- **M10 — Polish & hardening.** Empty/error states (§5.6), mobile QA pass, prompt-wording review, `cmd/admin reanalyze-all`, log quality, backup script tested by restoring one dump.
  *Done when:* the §1.5 acceptance scenario passes fully on a phone; no unhandled errors in logs during a full walkthrough.
- **M11 — Deploy.** Server provisioning (§13), certbot, systemd, real user (founder) account with 50 games, monitoring ping.
  *Done when:* the founder can use the product from their iPhone against the live domain.
- **M12 — Validation instrumentation (light).** Log key funnel events server-side (register → import → first review → first documentary → first training session). Read them manually. No analytics SDK.

---

## 15. Cost model

| Item | Monthly cost |
|---|---|
| Hetzner CX22 VPS (2 vCPU / 4 GB) | ~€4 |
| Stockfish (self-hosted, open source) | $0 |
| Lichess API / chess.com API | $0 |
| Lichess puzzle DB | $0 |
| Anthropic API for narratives (~500 games/mo × ~2 k tokens) | ~$5–10 |
| Domain (.com) | ~$1 (amortized) |
| Backups (local + B2 free tier) | $0 |
| **Total infra** | **~$10–15 / month** |
| Optional: Claude Pro (or other AI assistant) for development | $20 |
| Optional: Claude Code / Codex agent subscription (only worth it once the codebase is large) | $100–200 |

At MVP scale the LLM cost is negligible. Narrative cost scales linearly: ~$0.01–0.02/game depending on the model — at 5,000 games/mo it's still ~$50–100. If that becomes real, options in order: prompt caching, smaller model for easy games, one narrative per day per user. No payments in v1; when added, Stripe (~2.9% + 30¢) and a free/paid split (~10 games free).

---

## Appendix A — Developer workflow (iPhone-first)

The founder may build primarily from an iPhone. The only setup that actually works:

```
iPhone (Termius or a-Shell, SSH)
   └── VPS (the same or a second Hetzner box)
        └── tmux session
             └── the coding agent (Claude Code / OpenCode / etc.) running on the VPS
                  └── git repo → GitHub
```

- **tmux is the key**: SSH drop (phone locks) doesn't kill the agent session; reconnect with `tmux attach`.
- **Working Copy** (iOS git client) for browsing diffs and reviewing commits on the go.
- Claude.ai / this chat for architecture discussions and code review when away from the terminal.
- A laptop, if one is ever available, makes everything dramatically less painful — but the tmux-on-VPS setup above is genuinely usable without one.
- Practical notes: keep the repo on the VPS as the working copy; `git push` to GitHub as backup; run `make test` in the tmux window before each `make deploy`.

---

## Appendix B — v2 roadmap parking lot

Not for v1. Do not build these now; keep them in `docs/roadmap.md`.

1. **Puzzles from your own blunders** — the data already exists (`move_evals` + `critical_moments`); generate "review this position" cards from the user's own mistakes and mix them into training queues. Probably the highest-value v2 feature.
2. Accuracy v2 (volatility-adjusted, per-phase narrative), win-probability chart.
3. Opening repertoire analysis (win rate by opening, deviation from your repertoire).
4. Payments: Stripe, free tier (last 10 games) vs paid.
5. Email: verification, password reset, weekly weakness email digest.
6. OAuth (Google) login.
7. Public shareable review pages (opt-in) — growth loop.
8. Annotated PGN export (comments = moment explanations).
9. Tablebase integration for 7-piece endgames.
10. Deeper pattern detectors (opening-repertoire drift, endgame technique by structure).
11. Mobile PWA install + offline puzzle mode.
12. Coach/team accounts (multi-user dashboards).

---

## Appendix C — Glossary

| Term | Meaning |
|---|---|
| ply | one half-move; ply 0 = White's first move. move_number = floor(ply/2)+1 |
| cp / centipawn | 1/100 of a pawn; engine unit. 100 cp = 1 pawn advantage |
| eval_white | centipawn score from White's perspective, White-positive |
| cp_loss | how much the mover's position (best-play eval) dropped because of the played move |
| critical moment | a ply with cp_loss ≥ 100 (or missed mate) after suppression rules |
| concept tag | rule-detected chess concept attached to a critical moment (pin, fork, …) |
| primary tag | the single most explanatory tag on a moment |
| weakness profile | ranked concept tags by estimated ELO cost across games |
| documentary mode | interactive auto-playing narrated replay of a game |
| pattern spotlight | the dashboard deck of auto-detected cross-game insights, one swappable card at a time |
| commentary | the verified story of one critical moment, shown in documentary mode only |
| SEE | static exchange evaluation — material outcome of a capture sequence on one square |
| UCI | Universal Chess Interface — text protocol to talk to Stockfish |
| ECO | Encyclopaedia of Chess Openings — opening classification code (e.g., C50) |
