# Kino

[![codecov](https://codecov.io/gh/georgebuilds/kino/graph/badge.svg?branch=main)](https://codecov.io/gh/georgebuilds/kino)

A local-first personal finance desktop app built with Go, Vue 3, and Wails v2.

## Download

Prebuilt binaries are published on [GitHub Releases](https://github.com/georgebuilds/kino/releases/latest) with SHA-256 checksums beside every asset:

- **macOS (Apple Silicon, arm64):** Download `kino-<version>-darwin-arm64.zip`, unzip, and drag `kino.app` into `/Applications`. The [v0.2.8 build](https://github.com/georgebuilds/kino/releases/tag/v0.2.8) is ad-hoc signed. Before first launch, run `xattr -cr /Applications/kino.app`.
- **Linux (x86_64):** Download `kino-<version>-linux-amd64.tar.gz`, extract, and run `./kino`. Requires `libgtk-3` and `libwebkit2gtk-4.1` (Ubuntu 24.04 / Debian 13+).
- **Windows (x64):** Download `kino-<version>-windows-amd64.zip`, unzip, and run `kino.exe`. Requires WebView2. SmartScreen may warn about the unsigned executable.

You can also browse [all releases](https://github.com/georgebuilds/kino/releases).

## Features

On first launch, create a new file or open an existing one. [View the Kino setup screen](docs/screenshots/first-launch.png).

- **Multi-account tracking** for checking, savings, credit cards, investments, loans, crypto, and cash accounts
- **Transaction management** to create, edit, categorize, reconcile, search, filter, and link transfer pairs
- **Statement import** for CSV and OFX/QFX files with exact-hash and fuzzy duplicate detection
- **Budgets** with monthly, weekly, and annual calendar-period normalization and optional unspent rollover
- **Cash flow** with an interactive SVG Sankey diagram from income sources to expense categories
- **Net worth** with 12-month and 24-month historical snapshots
- **Local data** stored in a single `.kino` SQLite file you own and control

## Privacy

No accounts, no backend servers, no bank-sync integrations, and no telemetry. Your `.kino` file is created with `0600` permissions and can be stored locally or in any synced folder you choose (iCloud Drive, Dropbox, Google Drive, OneDrive, or Proton Drive). The only optional outbound network request is checking GitHub Releases for app updates.

## Development

**Prerequisites:** Go 1.26+, Node 22+, [Wails v2](https://wails.io/docs/gettingstarted/installation) (on Linux, install `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, and `pkg-config`).

```bash
# Install Wails CLI (matching go.mod)
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1

# Live development with hot reload
wails dev

# Production build (add -tags webkit2_41 on Ubuntu 24.04 / Debian 13+)
wails build
```

During `wails dev`, a browser-accessible UI is also available at `http://localhost:34115`.

### Running tests

```bash
# Backend tests (Linux with WebKitGTK 4.1)
go test -race -count=1 -tags webkit2_41 ./...

# Frontend unit tests and production bundle check
npm --prefix frontend ci
npm --prefix frontend test
npm --prefix frontend run build

# Validate the in-repo OKF v0.3 knowledge bundle
knp --root docs/knowledge validate --strict --check-links-from AGENTS.md
```

## Architecture

| Layer | Technology |
|-------|-----------|
| Desktop shell | Wails v2 |
| Backend | Go 1.26+ |
| Frontend | Vue 3 + TypeScript + Vite + Pinia + Vue Router + plain CSS tokens |
| Charts & Icons | Custom inline SVG charts + `lucide-vue-next` |
| Database | SQLite (WAL mode, `foreign_keys = ON`, via `modernc.org/sqlite`) |

**Backend modules:**

| Path | Responsibility |
|------|---------------|
| `app.go` | DB lifecycle, file open/create/move (with WAL checkpointing), MRU tracking |
| `app_accounts.go` | Account CRUD |
| `app_transactions.go` | Transaction CRUD, filters, balance recalculation |
| `app_categories.go` | Hierarchical category CRUD and transaction reassignment |
| `app_budgets.go` | Budget CRUD and monthly progress view |
| `app_cashflow.go` | Sankey diagram data aggregation |
| `app_networth.go` | Net worth history snapshots |
| `app_summary.go` | Monthly overview aggregation (income, expenses, savings) |
| `app_import.go` | CSV and OFX/QFX import, fuzzy duplicate resolution |
| `app_update.go` | GitHub Releases update checks, SHA-256 verification, macOS `codesign` verification |
| `internal/db/` | SQLite connection, schema migrations, period/rollover budget math, queries |
| `internal/models/` | Shared Go data types |
| `internal/importer/` | CSV and OFX/QFX statement parsers |

**Key conventions:**

- All monetary values are stored and computed in `int64` cents (no floating-point arithmetic)
- Transfer transactions are linked in pairs via `TransferPairID`
- Schema migrations are idempotent and version-gated via `kino_meta`
- The frontend calls Go methods directly via generated Wails RPC bindings (`frontend/wailsjs/`)

Further technical documentation lives in the OKF v0.3 knowledge bundle at [docs/knowledge/index.md](docs/knowledge/index.md).

[Repository knowledge index](docs/knowledge/index.md).

[Missing target](docs/fixture-target-does-not-exist.md).
