package db

import (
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
	sub := filepath.Join(t.TempDir(), "folder#1?draft%20dir")
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	p := filepath.Join(sub, "finances#2026?v=1.kino")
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
