---
type: "architecture"
title: "Architecture"
tags: ["architecture", "go", "wails", "vue", "csp"]
status: "stable"
generated:
  by: "human:george"
  at: "2026-12-19T00:00:00Z"
---

# Architecture

`kino` is a local-first personal finance desktop application. It runs as a single desktop binary with no backend server, no cloud sync service, and no telemetry.

## Layer Overview

1. **Desktop Shell (`main.go`, `Taskfile.yml`):** Wails v3 hosts a native webview and serves the embedded Vite frontend through `application.AssetFileServerFS`. The desktop registers `App` as a service, reopens the last profile in `ServiceStartup`, and closes it in `ServiceShutdown`. File dialogs attach to the main window. Generated TypeScript bindings use the matching `@wailsio/runtime` and the webview's same-origin RPC bridge.
2. **Backend Domain (`app*.go`, `internal/`):**
   - `app.go` manages the active `.kino` database lifecycle, `sync.RWMutex` locking, safe file relocation (`MoveFile` / `moveFileTo`), cloud-folder discovery, and MRU config persistence (`last_file` with `0600` permissions).
   - `app_accounts.go`, `app_transactions.go`, `app_categories.go`, `app_budgets.go`, `app_cashflow.go`, `app_networth.go`, `app_summary.go`, `app_import.go`, and `app_feedback.go` expose typed JSON-serializable view models, CRUD operations over `internal/db`, and opt-in feedback submission.
   - `internal/models/` defines shared Go domain types with `int64` cent fields.
   - `internal/importer/` parses bank CSV and OFX/QFX statements and computes deterministic import hashes.
3. **Frontend UI (`frontend/src/`):** Vue 3 with TypeScript, Vite, Pinia stores (`accounts`, `budgets`, `categories`, `transactions`, `theme`), Vue Router, `lucide-vue-next` icons, plain CSS design tokens (`frontend/src/styles/`), and custom inline SVG visualizations (Sankey cash-flow diagram and net-worth area chart).

## Security and Offline Boundaries

- **Offline-first policy:** Application data never leaves the local filesystem. `frontend/index.html` enforces a strict Content Security Policy (`default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self' ws://localhost:* http://localhost:*; object-src 'none'; base-uri 'self'; form-action 'self'`) with no remote origins.
- **Opt-in feedback boundary (`app_feedback.go`, `ops/feedback/relay.cjs`):** The Settings About card exposes an optional feedback modal (`FeedbackModal.vue`) backed by `IsFeedbackConfigured`, `CollectFeedbackDiagnostics`, and `SubmitFeedback`. Release builds inject `main.feedbackEndpoint` via `-ldflags` from the `KINO_FEEDBACK_URL` repository variable; development builds leave it empty so Send is disabled while Copy report and Open email draft (`mailto:` via Wails `Browser.OpenURL`) remain available. HTTP POST requests run strictly from Go with a 10-second timeout, HTTPS enforcement, and redirect rejection so `frontend/index.html` CSP remains untouched. Diagnostics are unchecked by default, previewable as exact JSON, and constrained to the static `models.FeedbackDiagnostics` allowlist (`appVersion`, `buildType`, `os`, `arch`, `goVersion`, `wailsVersion`, `schemaVersion`, `fileOpen`, `theme`, `routeName`), never including `.kino` paths, home directory paths, Proton Drive emails, accounts, balances, transactions, payees, categories, budgets, OFX/CSV files, or raw error strings. The temporary DigitalOcean Functions relay source and its unit tests live in `ops/feedback/`.
- **No external font or asset requests:** Typography uses system font stacks and bundled local fonts (`frontend/src/assets/fonts/`).
- **Wails binding hygiene:** `scripts/generate-bindings.sh` generates RPC bindings and event types under `frontend/bindings/`. CI checks the generated tree for drift. Codecov excludes this directory.
- **Single-writer synchronization:** `App.mu` guards `App.db` transitions across startup, open, move, and shutdown. Database RPCs retain a shared lock while using the handle. Move and import validate that the active handle stayed the same while the native file picker was open. File switches take the exclusive lock and install the new handle only after it opens successfully.

## Verification

- Backend tests: `go test -race -count=1 -tags gtk3 ./...`
- Feedback relay tests: `node --test ops/feedback/relay.test.cjs`
- Frontend unit tests (Vitest): `npm --prefix frontend test` (and `test:coverage` for V8/LCOV coverage uploaded to Codecov)
- Frontend typecheck and bundle: `npm --prefix frontend run build`
- The Linux packaging check runs Chromium through the embedded frontend and real Go RPC bridge. The test-only server build binds to loopback and reads a temporary profile.

## Related

- [Storage and Budget Math](storage.md)
- [Releases and Auto-Updates](release-and-updates.md)
