package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"kino/internal/models"
)

func TestParseTime_Variants(t *testing.T) {
	// Full RFC3339 with milliseconds.
	got := parseTime("2025-01-15T12:34:56.789Z")
	want := time.Date(2025, 1, 15, 12, 34, 56, 789_000_000, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("RFC3339+millis: got %v, want %v", got, want)
	}

	// Date-only.
	got = parseTime("2025-01-15")
	want = time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("date-only: got %v, want %v", got, want)
	}

	// Empty string should return zero time, no panic.
	got = parseTime("")
	if !got.IsZero() {
		t.Fatalf("empty: got %v, want zero time", got)
	}

	// Malformed string should return zero time, no panic.
	got = parseTime("not-a-date")
	if !got.IsZero() {
		t.Fatalf("malformed: got %v, want zero time", got)
	}
}

func TestOpen_PragmasEnabled(t *testing.T) {
	d := newTestDB(t)

	var journalMode string
	if err := d.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if strings.ToLower(journalMode) != "wal" {
		t.Fatalf("journal_mode = %q, want %q", journalMode, "wal")
	}

	var foreignKeys int
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	var busyTimeout int
	if err := d.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}
}

func TestOpen_ForeignKeysEnforcedAndCascade(t *testing.T) {
	d := newTestDB(t)

	// Invalid account_id must be rejected by foreign key enforcement.
	badTx := &models.Transaction{
		AccountID:   999999,
		Date:        mustDate(2025, 1, 1),
		AmountCents: -1000,
		Payee:       "Orphan",
	}
	if err := d.CreateTransaction(badTx); err == nil {
		t.Fatal("CreateTransaction with nonexistent account_id succeeded, want FK error")
	}

	// Invalid category_id on a budget must be rejected by foreign key enforcement.
	badBudget := &models.Budget{
		CategoryID:  999999,
		AmountCents: 10000,
		Period:      models.BudgetMonthly,
		StartDate:   mustDate(2025, 1, 1),
	}
	if err := d.CreateBudget(badBudget); err == nil {
		t.Fatal("CreateBudget with nonexistent category_id succeeded, want FK error")
	}

	// Deleting an account must cascade and delete its transactions.
	accID := insertTestAccount(t, d, "CascadeCheck")
	tx := &models.Transaction{
		AccountID:   accID,
		Date:        mustDate(2025, 2, 1),
		AmountCents: -2500,
		Payee:       "Cafe",
	}
	if err := d.CreateTransaction(tx); err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}

	if err := d.DeleteAccount(accID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	got, err := d.GetTransaction(tx.ID)
	if err != nil {
		t.Fatalf("GetTransaction after account delete: %v", err)
	}
	if got != nil {
		t.Fatalf("transaction %d still exists after account delete (ON DELETE CASCADE failed)", tx.ID)
	}
}

func TestOpen_NewFilePermissions0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not enforced on Windows")
	}

	p := filepath.Join(t.TempDir(), "perms.kino")
	d, err := Open(p)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Fatalf("new .kino file permissions = %04o, want 0600", perm)
	}
}

func TestOpen_PathWithSpecialURICharacters(t *testing.T) {
	folder, filename := "folder#1?draft%20dir", "finances#2026?v=1.kino"
	if runtime.GOOS == "windows" {
		folder, filename = "folder#1%20dir", "finances#2026 v=1.kino"
	}
	sub := filepath.Join(t.TempDir(), folder)
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	p := filepath.Join(sub, filename)
	d, err := Open(p)
	if err != nil {
		t.Fatalf("Open(%q): %v", p, err)
	}
	defer d.Close()

	var foreignKeys int
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	acc := &models.Account{Name: "URI Test", Type: models.AccountChecking, Currency: "USD"}
	if err := d.CreateAccount(acc); err != nil {
		t.Fatalf("CreateAccount on special-char path: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("expected DB file at exact path %q: %v", p, err)
	}
}

func TestMigrateV1ToV2_BackfillsOpeningBalanceCents(t *testing.T) {
	p := filepath.Join(t.TempDir(), "legacy-v1.kino")

	// Seed a real v1 database (without opening_balance_cents on accounts).
	if err := os.WriteFile(p, nil, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", sqliteDSN(p))
	if err != nil {
		t.Fatalf("sql.Open v1: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE kino_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		t.Fatalf("create kino_meta: %v", err)
	}
	if _, err := raw.Exec(schemav1); err != nil {
		t.Fatalf("exec schemav1: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO kino_meta(key, value) VALUES('schema_version', '1')`); err != nil {
		t.Fatalf("set schema_version=1: %v", err)
	}

	// 1) Zero-tx account with $500 opening balance.
	// 2) Account with $450 balance and -$50 tx -> opening balance $500.
	// 3) Account with -$50 balance and -$50 tx -> opening balance $0.
	// 4) Credit card with -$120 balance and -$20 tx -> opening balance -$100.
	if _, err := raw.Exec(`
		INSERT INTO accounts(id, name, type, balance_cents, currency) VALUES
			(1, 'Untouched', 'checking',    50000, 'USD'),
			(2, 'Active',    'checking',    45000, 'USD'),
			(3, 'ZeroOpen',  'checking',    -5000, 'USD'),
			(4, 'Card',      'credit_card', -12000, 'USD');
		INSERT INTO transactions(account_id, date, amount_cents, payee) VALUES
			(2, '2026-01-10', -5000, 'Groceries'),
			(3, '2026-01-11', -5000, 'Coffee'),
			(4, '2026-01-12', -2000, 'Streaming');
	`); err != nil {
		t.Fatalf("seed v1 rows: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close v1: %v", err)
	}

	// Reopen through the existing-file path used by the desktop.
	d, err := OpenExisting(p)
	if err != nil {
		t.Fatalf("Open(v1 -> v2): %v", err)
	}

	var ver int
	if err := d.QueryRow(`SELECT value FROM kino_meta WHERE key = 'schema_version'`).Scan(&ver); err != nil {
		t.Fatalf("read schema_version: %v", err)
	}
	if ver != 2 {
		t.Fatalf("schema_version = %d, want 2", ver)
	}

	want := map[int64]struct{ open, bal int64 }{
		1: {50000, 50000},
		2: {50000, 45000},
		3: {0, -5000},
		4: {-10000, -12000},
	}
	for id, exp := range want {
		if err := d.RecalcBalance(id); err != nil {
			t.Fatalf("RecalcBalance(%d): %v", id, err)
		}
		acc, err := d.GetAccount(id)
		if err != nil || acc == nil {
			t.Fatalf("GetAccount(%d): %v, %+v", id, err, acc)
		}
		if acc.OpeningBalanceCents != exp.open || acc.BalanceCents != exp.bal {
			t.Errorf("account %d: opening=%d balance=%d, want opening=%d balance=%d",
				id, acc.OpeningBalanceCents, acc.BalanceCents, exp.open, exp.bal)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatalf("close migrated db: %v", err)
	}

	// Re-opening a v2 database must be idempotent.
	d2, err := Open(p)
	if err != nil {
		t.Fatalf("reopen v2: %v", err)
	}
	defer d2.Close()
	acc1, err := d2.GetAccount(1)
	if err != nil || acc1 == nil || acc1.OpeningBalanceCents != 50000 || acc1.BalanceCents != 50000 {
		t.Fatalf("reopen account 1 = %+v, err=%v", acc1, err)
	}
}

func TestSchemaVersion_ReportsLatestMigration(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "schema.kino"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()
	got, err := d.SchemaVersion()
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if got != 2 {
		t.Fatalf("SchemaVersion = %d, want 2", got)
	}
}
