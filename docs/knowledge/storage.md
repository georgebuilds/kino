---
type: "storage"
title: "Storage and Budget Math"
tags: ["sqlite", "wal", "migrations", "budgets", "cents"]
status: "stable"
generated:
  by: "human:george"
  at: "2026-12-15T00:00:00Z"
---

# Storage and Budget Math

All user financial records live in a single `.kino` SQLite file managed by `internal/db/` via pure-Go `modernc.org/sqlite`.

## SQLite Connection and File Safety

- **URI DSN and PRAGMAs (`internal/db/db.go`):** The SQLite connection uses an escaped, absolute `file:` URI with the Windows drive letter in the path. It uses `mode=rw` for existing files and files that Kino creates exclusively before connecting. `db.OpenExisting` is used by the native Open action and MRU startup so a missing profile remains missing. The connection applies these `modernc.org/sqlite` parameters.
  - `_pragma=journal_mode(WAL)`
  - `_pragma=foreign_keys(1)`
  - `_pragma=busy_timeout(5000)`
- **Single writer:** The pool is constrained to `SetMaxOpenConns(1)` and `SetMaxIdleConns(1)`. Follow-up queries within a function (such as rollover lookbacks in `GetBudgetProgress`) close active `*sql.Rows` cursors before issuing additional queries on the same connection.
- **File permissions:** Newly created `.kino` files are pre-created exclusively with `O_CREATE|O_EXCL` and mode `0600` before `sql.Open` runs, matching `copyFileContents` and `saveLastFilePath`.
- **Safe relocation (`App.MoveFile` / `App.moveFileTo`):** Moving an open `.kino` file takes the exclusive app lock, checkpoints and closes the source, copies into a temporary file with mode `0600` beside the destination, and publishes it without replacing any existing path. An occupied destination is preserved and Settings asks for a different filename. Kino syncs the copy before publication and verifies its identity before and after retiring the source to a temporary sibling directory. If the destination changes during retirement, Kino restores the source without overwriting any file now occupying the original path. On failure it reopens the original ledger, using the recovery path if needed.

## Schema and Monetary Invariants

- **Integer cents everywhere:** Every monetary column (`balance_cents`, `opening_balance_cents`, `amount_cents`, `target_cents`, `current_cents`) is stored and calculated in `int64` cents. Floating-point money math is prohibited.
- **Versioned migrations:** `kino_meta` tracks `schema_version` (currently `2`). Migrations run inside transactions and are idempotent (`CREATE TABLE IF NOT EXISTS` plus `INSERT OR IGNORE` for the 12 seeded system categories). Migration v2 adds `accounts.opening_balance_cents INTEGER NOT NULL DEFAULT 0` and backfills existing rows with `balance_cents - COALESCE(SUM(transactions.amount_cents), 0)`.
- **Opening balances and recalculation:** `CreateAccount`, `UpdateAccount`, and `recalcBalance` compute `balance_cents = opening_balance_cents + COALESCE(SUM(transactions.amount_cents), 0)` atomically inside a single SQLite transaction. Editing `opening_balance_cents` in `AccountModal` refreshes the Pinia `accounts` store from the backend so derived balances and net worth stay in sync.
- **Referential integrity:** `transactions.account_id` cascades on account deletion (`ON DELETE CASCADE`); `budgets.category_id` cascades on category deletion; `transactions.category_id` and `transactions.transfer_pair_id` use `ON DELETE SET NULL`. `DeleteCategory` explicitly reassigns transactions to system category `12` (`Uncategorized`) atomically before deleting non-system categories.
- **Import deduplication:** Partial unique index `idx_transactions_import_hash` (`WHERE import_hash != ''`) makes bulk imports idempotent, complemented by fuzzy duplicate review and `MergeTransaction` (preferring OFX hashes over CSV hashes and keeping the source of the selected hash). Statement insertion, fuzzy matching, and the account balance update share one transaction. Fuzzy matching compares older rows from the other statement format (CSV versus OFX/QFX) with the same account, date, and amount. It supplies the batch IDs as a JSON array and excludes those rows from the existing candidates.
- **Atomic transaction balance updates:** Single-row transaction creates, updates (including cross-account moves), deletes, and duplicate resolutions (`CreateTransactionAndRecalc`, `UpdateTransactionAndRecalc`, `DeleteTransactionAndRecalc`, `MergeTransaction`) execute the row mutation and affected account balance recalculation inside one SQLite transaction.
- **RPC calendar date serialization:** `models.Transaction` and `models.Budget` JSON unmarshaling accepts both RFC 3339 timestamps and `YYYY-MM-DD` calendar dates while frontend forms normalize date-only inputs to RFC 3339 UTC midnight (`YYYY-MM-DDT00:00:00Z`) and anchor calendar-date display at local noon (`T12:00:00`) to avoid timezone-offset day shifts.

## Net Worth History

Monthly snapshots walk backward from current `accounts.balance_cents` (which already includes `opening_balance_cents`) by subtracting each month's transaction totals, so opening balances are preserved once across prior months without double-counting. Calendar stepping starts on the first of the current month to keep month labels and deltas in order.

## Calendar-Period and Rollover Budget Math

`internal/db/budgets.go` computes `BudgetWithSpend` for a half-open calendar window `[dateFrom, dateTo)`:

- **Period normalization (`PeriodTargetCents`):**
  - `monthly`: exact `amount_cents * months` for full calendar months (pro-rata by day otherwise).
  - `weekly`: integer half-up pro-rata by window days (`round(amount_cents * days / 7)`), yielding exact `4x` for a 28-day February and exact `1x` for a 7-day window.
  - `annual`: exact integer half-up monthly slice (`round(amount_cents * months / 12)`) for whole-month windows (pro-rata by 365/366 days otherwise).
- **Unspent rollover (`computeRolloverCents`):** When `rolls_over` is enabled, `GetBudgetProgress` sums non-transfer prior expenses by month from the budget's start month up to the requested window and carries forward positive unspent balances (`carry = max(0, target + carry - spent)`). Overspending resets carry-over to `0` rather than accumulating negative debt.
- **Effective vs. base target:** `BudgetLine.BudgetCents` reports `EffectiveBudgetCents = PeriodBudgetCents + RolloverCents` for progress display, while the frontend edit modal loads the raw `Budget` row from `ListBudgets` so editing preserves the base target, period, and start date.

## Related

- [Architecture](architecture.md)
- [Releases and Auto-Updates](release-and-updates.md)
