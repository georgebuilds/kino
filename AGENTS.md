# AGENTS.md — Kino

Guidance for AI agents working on this codebase.

Repository architecture, storage, and release documentation lives in the OKF v0.3 knowledge bundle at [docs/knowledge/index.md](docs/knowledge/index.md). Update the relevant concept files in the same pull request whenever architecture, storage, budget math, or release behavior changes.

## What This Project Is

Kino is a local-first personal finance desktop app. Users track accounts, transactions, budgets, cash flow, and net worth. All data lives in a `.kino` SQLite file on the user's machine. There is no backend server, no sync service, and no accounts.

Tech stack: **Go 1.26+ + Wails v3** (desktop shell) + **Vue 3 + TypeScript + Vite + plain CSS tokens** (frontend) + **SQLite** (`modernc.org/sqlite`, WAL mode, `foreign_keys = ON`).

## Repo Layout

```
/
├── main.go                  # Wails entry point, window config, app binding
├── app.go                   # Core App struct: DB lifecycle, file ops, MoveFile, MRU
├── app_accounts.go          # Account CRUD
├── app_budgets.go           # Budget CRUD + progress view
├── app_cashflow.go          # Sankey diagram data generation
├── app_categories.go        # Category CRUD (hierarchical)
├── app_feedback.go          # Opt-in HTTPS feedback submission & allowlisted diagnostics
├── app_import.go            # CSV/OFX import, duplicate detection
├── app_networth.go          # Net worth history snapshots
├── app_summary.go           # Monthly aggregation (income/expenses/savings)
├── app_transactions.go      # Transaction CRUD, filters, balance recalculation
├── app_update.go            # GitHub Releases updater, SHA-256 & codesign verification
├── internal/
│   ├── db/                  # SQLite connection, schema migrations, budget math, queries
│   ├── models/              # Shared Go types (Account, Transaction, Category, Budget, Feedback)
│   └── importer/            # CSV and OFX/QFX parsers
├── frontend/
│   ├── src/
│   │   ├── components/      # Vue components
│   │   ├── stores/          # Pinia stores + Vitest unit tests
│   │   ├── styles/          # CSS custom properties, typography, base styles
│   │   ├── utils/           # Currency formatting, icon map + Vitest unit tests
│   │   └── views/           # Page-level Vue views
│   ├── wailsjs/             # Auto-generated Wails RPC bindings (do not edit)
│   └── package.json
├── docs/knowledge/          # OKF v0.3 repository knowledge bundle
├── landing/                 # Static GitHub Pages landing site + llms.txt
├── ops/feedback/            # Temporary DigitalOcean Functions feedback relay & tests
├── scripts/                 # Git worktree bootstrap/teardown scripts
├── Makefile                 # Worktree lifecycle & frontend convenience targets
├── Taskfile.yml             # Wails development and native build tasks
└── go.mod
```

## Architecture Rules

- **Cents everywhere.** All monetary values are `int64` cents. Never use `float64` for money.
- **Single writer.** SQLite is opened with `SetMaxOpenConns(1)`, WAL mode, `foreign_keys = ON`, and `busy_timeout = 5000` via URI `_pragma` parameters, with `0600` permissions on newly created `.kino` files. Do not add concurrent writers.
- **No remote calls.** This app is intentionally offline-first. Do not add HTTP calls to external services or remote assets/fonts (the only optional outbound network calls are GitHub Releases update verification in `app_update.go` and user-initiated feedback submission in `app_feedback.go`, both strictly from Go with `feedbackEndpoint` empty by default in dev builds). Maintain the strict CSP `<meta>` in `frontend/index.html`.
- **Wails RPC boundary.** The desktop registers `App` as a Wails service. Exported service methods are exposed to JavaScript through generated bindings. Wails reserves its service lifecycle methods for startup and shutdown. RPC return types must be JSON-serializable and can return an `error`.
- **Frontend bindings are generated.** Run `bash scripts/generate-bindings.sh` with the Wails CLI version from `go.mod`. Do not edit the output under `frontend/bindings/`.
- **Schema migrations are idempotent.** All DDL changes go through the migration system in `internal/db/`. Each migration checks the current `schema_version` in `kino_meta` before applying. Increment the version.
- **Transfer pairs.** A transfer between two accounts creates two linked transaction rows joined by `TransferPairID`. Both rows must be created/deleted/updated together.
- **Foreign keys are on.** SQLite is opened with `_pragma=foreign_keys(1)`. Respect referential integrity.

## Development Commands

```bash
# Live dev with hot reload
wails3 dev -port 34115

# Production build (run on the target OS)
wails3 build

# Backend tests (Linux with WebKitGTK 4.1)
go test -race -count=1 -tags gtk3 ./...

# Frontend tests, typecheck, and build (from repo root)
npm --prefix frontend ci
npm --prefix frontend test
npm --prefix frontend run build

# Feedback relay tests
node --test ops/feedback/relay.test.cjs

# Knowledge bundle validation
knp --root docs/knowledge validate --strict --check-links-from AGENTS.md
```

## Worktree Lifecycle

For git worktrees, use the idempotent `Makefile` targets backed by `scripts/tree-bootstrap.sh` and `scripts/tree-teardown.sh`:

```bash
make tree-bootstrap   # prepare shared Go caches, hydrate frontend/node_modules, ensure frontend/dist placeholder
make tree-teardown    # remove worktree-local build/test artifacts while preserving shared Go & npm caches
```

`tree-bootstrap` ensures shared `GOMODCACHE`/`GOCACHE` directories exist, runs `go mod download` when `go` is installed (exiting cleanly with a warning if absent), hydrates `frontend/node_modules` via lockfile-verified hardlink/clone from the primary checkout or a shared npm cache, and creates a minimal `frontend/dist/index.html` placeholder if `frontend/dist` is empty so `//go:embed` compiles before a full frontend build. `tree-teardown` removes `frontend/node_modules`, `frontend/dist`, `build/bin`, `coverage.txt`, and `/kino` without touching shared caches.

## Key Data Types (`internal/models/`)

- `Account` — id, name, type, institution, balance_cents, currency, is_hidden, sort_order
- `Transaction` — id, account_id, date, amount_cents, payee, category_id, is_transfer, transfer_pair_id, is_reconciled, import_hash
- `Category` — id, name, parent_id, color, icon, is_income, is_system, sort_order
- `Budget` — id, category_id, amount_cents, period (`monthly`/`weekly`/`annual`), rolls_over, start_date, end_date
- `FeedbackSubmission` / `FeedbackReceipt` / `FeedbackDiagnostics` — opt-in feedback payload, relay receipt, and strictly allowlisted app diagnostics (never paths or financial data)

## Common Patterns

**Adding a new App method:**
1. Add the method to the appropriate `app_*.go` file (or create a new one).
2. The method must be on the `App` struct and exported.
3. Run `bash scripts/generate-bindings.sh` to regenerate frontend bindings in `frontend/bindings/`.
4. Call from Vue via the generated binding, e.g. `import { MyMethod } from '../../bindings/kino/app'`.

**Adding a DB column / table:**
1. Add a new migration in `internal/db/` that checks `schema_version` before running.
2. Increment the version constant.
3. Update the relevant `models/` struct.
4. Update any queries that SELECT or INSERT the affected table.

**Modifying import logic:**
- CSV parser: `internal/importer/csv.go`
- OFX parser: `internal/importer/ofx.go`
- Duplicate detection (exact hash + fuzzy): `app_import.go`

## What to Avoid

- Do not use `float64` for any monetary computation.
- Do not edit `frontend/bindings/` — it is generated.
- Do not open additional SQLite connections; reuse `app.db`.
- Do not add external API calls, remote fonts, or telemetry.
- Do not break the transfer-pair invariant (both sides must stay in sync).

## Knowledge Bundle Map

- [Bundle Index](docs/knowledge/index.md)
- [Activity Log](docs/knowledge/log.md)
- [Architecture](docs/knowledge/architecture.md)
- [Storage and Budget Math](docs/knowledge/storage.md)
- [Releases and Auto-Updates](docs/knowledge/release-and-updates.md)
