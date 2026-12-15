package db

import (
	"path/filepath"
	"testing"

	"kino/internal/models"
)

// newTestDB creates a fresh on-disk .kino DB scoped to t.TempDir().
func newTestDB(t *testing.T) *DB {
	t.Helper()
	p := filepath.Join(t.TempDir(), "test.kino")
	d, err := Open(p)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestCreateAndListAccounts(t *testing.T) {
	d := newTestDB(t)

	visible := &models.Account{
		Name: "Everyday", Type: models.AccountChecking, BalanceCents: 12345,
		Currency: "USD", IsHidden: false,
	}
	hidden := &models.Account{
		Name: "Old Savings", Type: models.AccountSavings, BalanceCents: 9999,
		Currency: "USD", IsHidden: true,
	}
	if err := d.CreateAccount(visible); err != nil {
		t.Fatalf("create visible: %v", err)
	}
	if err := d.CreateAccount(hidden); err != nil {
		t.Fatalf("create hidden: %v", err)
	}

	listed, err := d.ListAccounts()
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("ListAccounts returned %d accounts, want 1 (hidden excluded)", len(listed))
	}
	if listed[0].ID != visible.ID || listed[0].Name != "Everyday" {
		t.Fatalf("listed account = %+v, want visible account %+v", listed[0], visible)
	}

	// The hidden account should be returned when we ask for it directly.
	all, err := d.listAccounts(true)
	if err != nil {
		t.Fatalf("listAccounts(true): %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("listAccounts(true) returned %d accounts, want 2", len(all))
	}
}

func TestDeleteAccount_Succeeds(t *testing.T) {
	d := newTestDB(t)

	a := &models.Account{Name: "Doomed", Type: models.AccountChecking, Currency: "USD"}
	if err := d.CreateAccount(a); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Regression: DeleteAccount used to reference a non-existent is_system column.
	if err := d.DeleteAccount(a.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	got, err := d.GetAccount(a.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got != nil {
		t.Fatalf("GetAccount after delete = %+v, want nil", got)
	}
}

func TestRecalcBalance(t *testing.T) {
	d := newTestDB(t)

	a := &models.Account{Name: "Calc", Type: models.AccountChecking, BalanceCents: 0, Currency: "USD"}
	if err := d.CreateAccount(a); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Three transactions: +500, -200, +50  → balance should be 350.
	amounts := []int64{500, -200, 50}
	for i, amt := range amounts {
		tx := &models.Transaction{
			AccountID:   a.ID,
			Date:        mustDate(2025, 1, 10+i),
			AmountCents: amt,
			Payee:       "n/a",
		}
		if err := d.CreateTransaction(tx); err != nil {
			t.Fatalf("create tx %d: %v", i, err)
		}
	}

	if err := d.RecalcBalance(a.ID); err != nil {
		t.Fatalf("RecalcBalance: %v", err)
	}
	got, err := d.GetAccount(a.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got == nil {
		t.Fatal("GetAccount returned nil")
	}
	if got.BalanceCents != 350 {
		t.Fatalf("BalanceCents = %d, want 350", got.BalanceCents)
	}
}

func TestGetAccount_Missing_ReturnsNilNil(t *testing.T) {
	d := newTestDB(t)

	got, err := d.GetAccount(99999)
	if err != nil {
		t.Fatalf("GetAccount(99999): %v", err)
	}
	if got != nil {
		t.Fatalf("GetAccount(99999) = %+v, want nil", got)
	}
}

func TestRecalcBalance_NoTransactions_PreservesOpeningBalance(t *testing.T) {
	d := newTestDB(t)

	nonZero := &models.Account{Name: "NoTxAcct", Type: models.AccountChecking, OpeningBalanceCents: 999, Currency: "USD"}
	if err := d.CreateAccount(nonZero); err != nil {
		t.Fatalf("CreateAccount nonZero: %v", err)
	}
	zero := &models.Account{Name: "ZeroAcct", Type: models.AccountChecking, OpeningBalanceCents: 0, Currency: "USD"}
	if err := d.CreateAccount(zero); err != nil {
		t.Fatalf("CreateAccount zero: %v", err)
	}

	if err := d.RecalcBalance(nonZero.ID); err != nil {
		t.Fatalf("RecalcBalance nonZero: %v", err)
	}
	if err := d.RecalcBalance(zero.ID); err != nil {
		t.Fatalf("RecalcBalance zero: %v", err)
	}

	gotNonZero, err := d.GetAccount(nonZero.ID)
	if err != nil || gotNonZero == nil {
		t.Fatalf("GetAccount nonZero: %v, %+v", err, gotNonZero)
	}
	if gotNonZero.BalanceCents != 999 || gotNonZero.OpeningBalanceCents != 999 {
		t.Fatalf("nonZero = (bal:%d, open:%d), want (999, 999)", gotNonZero.BalanceCents, gotNonZero.OpeningBalanceCents)
	}

	gotZero, err := d.GetAccount(zero.ID)
	if err != nil || gotZero == nil {
		t.Fatalf("GetAccount zero: %v, %+v", err, gotZero)
	}
	if gotZero.BalanceCents != 0 || gotZero.OpeningBalanceCents != 0 {
		t.Fatalf("zero = (bal:%d, open:%d), want (0, 0)", gotZero.BalanceCents, gotZero.OpeningBalanceCents)
	}

	// Adding then deleting a transaction must keep opening balance intact.
	tx := &models.Transaction{AccountID: nonZero.ID, Date: mustDate(2025, 2, 1), AmountCents: -250, Payee: "Coffee"}
	if err := d.CreateTransactionAndRecalc(tx); err != nil {
		t.Fatalf("CreateTransactionAndRecalc: %v", err)
	}
	afterAdd, _ := d.GetAccount(nonZero.ID)
	if afterAdd.BalanceCents != 749 {
		t.Fatalf("BalanceCents after add = %d, want 749", afterAdd.BalanceCents)
	}
	if err := d.DeleteTransactionAndRecalc(tx.ID); err != nil {
		t.Fatalf("DeleteTransactionAndRecalc: %v", err)
	}
	afterDel, _ := d.GetAccount(nonZero.ID)
	if afterDel.BalanceCents != 999 {
		t.Fatalf("BalanceCents after delete = %d, want 999", afterDel.BalanceCents)
	}
}

func TestUpdateAccount(t *testing.T) {
	d := newTestDB(t)

	a := &models.Account{Name: "Before", Type: models.AccountChecking, OpeningBalanceCents: 100, Currency: "USD"}
	if err := d.CreateAccount(a); err != nil {
		t.Fatalf("create: %v", err)
	}

	a.Name = "After"
	a.OpeningBalanceCents = 9999
	a.Currency = "EUR"
	if err := d.UpdateAccount(a); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}

	got, err := d.GetAccount(a.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got == nil {
		t.Fatal("GetAccount returned nil after update")
	}
	if got.Name != "After" || got.OpeningBalanceCents != 9999 || got.BalanceCents != 9999 || got.Currency != "EUR" {
		t.Fatalf("UpdateAccount did not persist: got %+v", got)
	}
}

func TestUpdateAccount_RecomputesBalanceAtomicallyWithTransactions(t *testing.T) {
	d := newTestDB(t)

	a := &models.Account{Name: "Checking", Type: models.AccountChecking, OpeningBalanceCents: 10000, Currency: "USD"}
	if err := d.CreateAccount(a); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if a.BalanceCents != 10000 {
		t.Fatalf("initial BalanceCents = %d, want 10000", a.BalanceCents)
	}

	tx := &models.Transaction{AccountID: a.ID, Date: mustDate(2025, 3, 1), AmountCents: -2500, Payee: "Market"}
	if err := d.CreateTransactionAndRecalc(tx); err != nil {
		t.Fatalf("CreateTransactionAndRecalc: %v", err)
	}

	// Updating opening balance recomputes balance = 15000 + (-2500) = 12500.
	a.OpeningBalanceCents = 15000
	if err := d.UpdateAccount(a); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	if a.BalanceCents != 12500 {
		t.Fatalf("returned BalanceCents = %d, want 12500", a.BalanceCents)
	}
	got, err := d.GetAccount(a.ID)
	if err != nil || got == nil {
		t.Fatalf("GetAccount: %v, %+v", err, got)
	}
	if got.OpeningBalanceCents != 15000 || got.BalanceCents != 12500 {
		t.Fatalf("stored = (open:%d, bal:%d), want (15000, 12500)", got.OpeningBalanceCents, got.BalanceCents)
	}

	// Trigger aborting balance_cents update must roll back opening_balance_cents too.
	if _, err := d.Exec(`
		CREATE TRIGGER fail_balance_recalc
		BEFORE UPDATE OF balance_cents ON accounts
		BEGIN
			SELECT RAISE(ABORT, 'recalc aborted');
		END;
	`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	a.Name = "ShouldRollBack"
	a.OpeningBalanceCents = 99999
	if err := d.UpdateAccount(a); err == nil {
		t.Fatal("UpdateAccount succeeded despite balance_cents trigger abort")
	}

	afterAbort, err := d.GetAccount(a.ID)
	if err != nil || afterAbort == nil {
		t.Fatalf("GetAccount after abort: %v, %+v", err, afterAbort)
	}
	if afterAbort.Name != "Checking" || afterAbort.OpeningBalanceCents != 15000 || afterAbort.BalanceCents != 12500 {
		t.Fatalf("expected atomic rollback, got %+v", afterAbort)
	}
}
