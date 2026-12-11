---
type: "architecture"
title: "Architecture"
tags: ["architecture", "go", "wails", "vue", "csp"]
status: "stable"
generated:
  by: "human:george"
  at: "2026-12-07T00:00:00Z"
---

# Architecture

`kino` is a local-first personal finance desktop application. It runs as a single desktop binary with no backend server, no cloud sync service, and no telemetry.

## Layer Overview

1. **Desktop Shell (`main.go`, `wails.json`):** Wails v2 hosts the native webview window and embeds the compiled Vite frontend (`//go:embed all:frontend/dist`) through `assetserver.Options`. Exported methods on the `App` struct (`app*.go`) are exposed to JavaScript through generated bindings in `frontend/wailsjs/`.
2. **Backend Domain (`app*.go`, `internal/`):**
   - `app.go` manages the active `.kino` database lifecycle, `sync.RWMutex` locking, safe file relocation (`MoveFile` / `moveFileTo`), cloud-folder discovery, and MRU config persistence (`last_file` with `0600` permissions).
   - `app_accounts.go`, `app_transactions.go`, `app_categories.go`, `app_budgets.go`, `app_cashflow.go`, `app_networth.go`, `app_summary.go`, and `app_import.go` expose typed JSON-serializable view models and CRUD operations over `internal/db`.
   - `internal/models/` defines shared Go domain types with `int64` cent fields.
   - `internal/importer/` parses bank CSV and OFX/QFX statements and computes deterministic import hashes.
3. **Frontend UI (`frontend/src/`):** Vue 3 with TypeScript, Vite, Pinia stores (`accounts`, `budgets`, `categories`, `transactions`, `theme`), Vue Router, `lucide-vue-next` icons, plain CSS design tokens (`frontend/src/styles/`), and custom inline SVG visualizations (Sankey cash-flow diagram and net-worth area chart).

## Security and Offline Boundaries

- **Offline-first policy:** Application data never leaves the local filesystem. `frontend/index.html` enforces a strict Content Security Policy (`default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self' ws://localhost:* http://localhost:*; object-src 'none'; base-uri 'self'; form-action 'self'`) with no remote origins.
- **No external font or asset requests:** Typography uses system font stacks and bundled local fonts (`frontend/src/assets/fonts/`).
- **Wails binding hygiene:** Generated bindings live under `frontend/wailsjs/` and must not be hand-edited; `codecov.yml` excludes `frontend/wailsjs/**`.
- **Single-writer synchronization:** `App.mu` guards `App.db` transitions across startup, open, move, and shutdown. Database RPCs retain a shared lock while using the handle. Move and import validate that the active handle stayed the same while the native file picker was open. File switches take the exclusive lock and install the new handle only after it opens successfully.

## Verification

- Backend tests: `go test -race -count=1 -tags webkit2_41 ./...`
- Frontend unit tests (Vitest): `npm --prefix frontend test` (and `test:coverage` for V8/LCOV coverage uploaded to Codecov)
- Frontend typecheck and bundle: `npm --prefix frontend run build`

## Related

- [Storage and Budget Math](storage.md)
- [Releases and Auto-Updates](release-and-updates.md)
