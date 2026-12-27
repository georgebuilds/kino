# Activity Log

## 2026-12-27

- Migrated the [desktop shell](architecture.md) to Wails 3.2.0, shared the [native package and updater checks](release-and-updates.md) between releases and CI, and hardened [existing profile opening](storage.md). Recorded the [migration checklist and dependency trials](wails-migration.md) for Degu.

## 2026-12-19

- Added an opt-in [in-app feedback form and temporary relay](architecture.md): added `FeedbackModal.vue` (`useFeedbackForm.ts` and `FeedbackModal.test.ts`) opened from the Settings About card with category chips, a privacy warning, unchecked-by-default diagnostics with verbatim JSON preview, a static "Never included" list, optional reply email, inline receipt/error handling, and Copy report / Open email draft fallbacks.
- Added Go feedback submission and allowlisted diagnostics in `app_feedback.go`, `app_feedback_test.go`, `internal/models/feedback.go`, and `db.SchemaVersion()` (`internal/db/db.go`), keeping `frontend/index.html` CSP unchanged and injecting `main.feedbackEndpoint` via `-ldflags` from `vars.KINO_FEEDBACK_URL` across all three OS builds in `.github/workflows/release.yml`.
- Committed the temporary DigitalOcean Functions relay source (`ops/feedback/relay.cjs`) and zero-dependency `node:test` suite (`ops/feedback/relay.test.cjs`), wired into `.github/workflows/ci.yml`.

## 2026-12-15

- Added [schema migration v2 (`accounts.opening_balance_cents`)](storage.md) with backfill from existing balances minus transaction sums, atomic balance recomputation in `CreateAccount`, `UpdateAccount`, and `recalcBalance`, editable opening balance in `AccountModal`, and backend-synced Pinia account updates while keeping `GetNetWorthHistory` anchored on `balance_cents` without double-counting.
- Hardened [transaction atomicity and RPC date serialization](storage.md): wrapped single-row transaction creates, updates, deletes, and duplicate merges with balance recalculation inside single SQLite transactions; accepted both `YYYY-MM-DD` and RFC 3339 date payloads on Go models and normalized frontend date submissions/display; fixed UTF-8 BOM CSV header parsing, OFX v2 `<CCACCTFROM>` account ID extraction, deficit-month cash-flow allocation, modal save error handling, setup file-picker cancellation, stale filter/balance refreshes, category reparenting subtree depth checks, and budget month-navigation concurrency.
- Updated [macOS auto-update relaunch](release-and-updates.md) to invoke `open -n -a` before quitting so macOS starts a new instance of the replaced bundle.

## 2026-12-13

- Documented [README-only CI and the full coverage path](release-and-updates.md).
- Updated the [project site download policy](release-and-updates.md) to feature a verified tag with platform archives, checksum sidecars, and a link to the latest release.

## 2026-12-07

- Fixed `.github/workflows/release.yml` for retired `macos-14` runners and optional Apple code signing: upgraded `build_mac` to `macos-15`, added a `sign_mac` workflow dispatch input (default `true`) with automatic fallback to ad-hoc signing (`codesign --force --deep --sign -`) and `mac_signed` output driving release notes (`xattr -cr` guidance when ad-hoc signed), added an empty-release artifact guard in `release`, and updated `docs/knowledge/release-and-updates.md`.
- Hardened SQLite opening (`internal/db/db.go`), `MoveFile` concurrency and WAL checkpointing (`app.go`), auto-updater integrity (`app_update.go`), and frontend security: switched `modernc.org/sqlite` DSN to URI-escaped `_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)`, enforced `0600` creation permissions on new `.kino` files, serialized `MoveFile` under `App.mu` with `PRAGMA wal_checkpoint(TRUNCATE)` before closing/renaming, enabled `selfupdate.SHAValidator` plus macOS `.sha256` and `codesign --verify --deep --strict` checks and zip symlink rejection, and added a strict offline CSP `<meta>` in `frontend/index.html` while removing the remote Google Fonts `@import`.
- Implemented integer-cent calendar-period normalization (`monthly`, `weekly`, `annual`) and unspent rollover carry-over in `internal/db/budgets.go` (`PeriodTargetCents`, `GetBudgetProgress`), wired base-budget preservation and period selection into `BudgetsView.vue` / `BudgetModal.vue`, fixed a descendant-exclusion cycle bug in `frontend/src/stores/categories.ts`, and added an initial Vitest unit test suite with V8 coverage reporting in CI.
- Cleaned up repository hygiene and standardized docs/CI/release workflows: removed unused `internal/keychain`, `github.com/zalando/go-keyring`, `d3`, and `@types/d3`; scoped Dependabot `/frontend` npm bumps to minor/patch and ignored TypeScript major bumps; moved the GitHub Pages landing site from `docs/` to `landing/` with dynamic release version tagging and `landing/llms.txt`; added this OKF v0.3 knowledge bundle (`docs/knowledge/`) with CI `knp` validation; and aligned `.github/workflows/release.yml` to least-privilege permissions, Node 22, Wails `v2.17.1`, and `ubuntu-24.04` + `-tags webkit2_41`.
