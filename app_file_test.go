package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"kino/internal/db"
	"kino/internal/models"
)

func TestCopyFileContents_HappyPath(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")

	if err := os.WriteFile(src, []byte("hello"), 0600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	if _, err := copyFileContents(src, dst); err != nil {
		t.Fatalf("copyFileContents: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("dst content = %q, want %q", string(got), "hello")
	}

}

func TestCopyFileContents_DestExists_PreservesDestination(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")

	if err := os.WriteFile(src, []byte("new content"), 0600); err != nil {
		t.Fatalf("write src: %v", err)
	}
	// Pre-create dst with different content
	if err := os.WriteFile(dst, []byte("old content"), 0600); err != nil {
		t.Fatalf("write dst: %v", err)
	}

	if _, err := copyFileContents(src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("copyFileContents should reject existing dst: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != "old content" {
		t.Errorf("dst content = %q, want %q", string(got), "old content")
	}
}

func TestCopyFileContents_MissingSource_Errors(t *testing.T) {
	dir := t.TempDir()
	_, err := copyFileContents(filepath.Join(dir, "nonexistent.txt"), filepath.Join(dir, "dst.txt"))
	if err == nil {
		t.Error("expected error for missing source")
	}
}

func TestSaveAndLoadLastFilePath(t *testing.T) {
	isolateProfileConfig(t)
	const want = "/some/path/test.kino"
	if err := saveLastFilePath(want); err != nil {
		t.Fatalf("saveLastFilePath: %v", err)
	}
	got, err := lastFilePath()
	if err != nil {
		t.Fatalf("lastFilePath: %v", err)
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCloudFolderSuggestions_NoFoldersReturnsEmptySlice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got := NewApp().CloudFolderSuggestions()
	if got == nil || len(got) != 0 {
		t.Fatalf("CloudFolderSuggestions() = %#v, want an empty non-nil slice", got)
	}
}

func TestOpenPath_NewFile_ReturnsOpenState(t *testing.T) {
	isolateProfileConfig(t)
	a := &App{}
	p := filepath.Join(t.TempDir(), "new.kino")
	state, err := a.openPath(p, true)
	if err != nil {
		t.Fatalf("openPath: %v", err)
	}
	if !state.IsOpen {
		t.Error("IsOpen should be true")
	}
	if !state.IsNew {
		t.Error("IsNew should be true")
	}
	if state.Path != p {
		t.Errorf("Path = %q, want %q", state.Path, p)
	}
	if a.db == nil {
		t.Error("App.db should be set after openPath")
	}
	_ = a.db.Close()
}

func TestMoveFileTo_PreservesRecentWALWrites(t *testing.T) {
	isolateProfileConfig(t)
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	oldPath := filepath.Join(srcDir, "original.kino")
	newPath := filepath.Join(dstDir, "moved.kino")

	a := &App{}
	if _, err := a.openPath(oldPath, true); err != nil {
		t.Fatalf("openPath: %v", err)
	}
	defer func() {
		if a.db != nil {
			_ = a.db.Close()
		}
	}()

	// Confirm WAL mode is active before writing.
	var mode string
	if err := a.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if strings.ToLower(mode) != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}

	// Write fresh data that lives in the WAL until checkpointed.
	acc := &models.Account{Name: "WAL Checking", Type: models.AccountChecking, Currency: "USD"}
	if err := a.db.CreateAccount(acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	tx := &models.Transaction{
		AccountID:   acc.ID,
		Date:        mustDate(2025, 11, 5),
		AmountCents: -4250,
		Payee:       "WAL Coffee",
	}
	if err := a.db.CreateTransaction(tx); err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}

	state, err := a.moveFileTo(newPath, a.db)
	if err != nil {
		t.Fatalf("moveFileTo: %v", err)
	}
	if !state.IsOpen || state.Path != newPath {
		t.Fatalf("FileState = %+v, want IsOpen=true Path=%q", state, newPath)
	}

	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Errorf("old file %q should no longer exist (stat err: %v)", oldPath, err)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("moved file %q missing: %v", newPath, err)
	}

	// Verify the moved DB contains the recent writes both via App.db and a fresh Open.
	gotTx, err := a.db.GetTransaction(tx.ID)
	if err != nil {
		t.Fatalf("GetTransaction on moved App.db: %v", err)
	}
	if gotTx == nil || gotTx.Payee != "WAL Coffee" || gotTx.AmountCents != -4250 {
		t.Fatalf("moved App.db transaction = %+v, want WAL Coffee / -4250", gotTx)
	}

	_ = a.db.Close()
	a.db = nil

	reopened, err := db.Open(newPath)
	if err != nil {
		t.Fatalf("db.Open(%q): %v", newPath, err)
	}
	defer reopened.Close()

	gotReopened, err := reopened.GetTransaction(tx.ID)
	if err != nil {
		t.Fatalf("GetTransaction on reopened DB: %v", err)
	}
	if gotReopened == nil || gotReopened.Payee != "WAL Coffee" || gotReopened.AmountCents != -4250 {
		t.Fatalf("reopened transaction = %+v, want WAL Coffee / -4250", gotReopened)
	}
}

func TestOpenPath_FailedSwitchKeepsCurrentDatabase(t *testing.T) {
	a := newTestApp(t)
	insertTestAccount(t, a, "Existing ledger")
	if _, err := a.openPath(filepath.Join(t.TempDir(), "missing", "other.kino"), false); err == nil {
		t.Fatal("expected inaccessible path to fail")
	}
	accounts, err := a.ListAccounts()
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Existing ledger" {
		t.Fatalf("original ledger unavailable: accounts=%v, err=%v", accounts, err)
	}
}

func TestMoveFileTo_RejectsStaleSource(t *testing.T) {
	isolateProfileConfig(t)
	a := newTestApp(t)
	source := a.db
	newPath := filepath.Join(t.TempDir(), "current.kino")
	if _, err := a.openPath(newPath, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.ServiceShutdown() })

	destination := filepath.Join(t.TempDir(), "destination.kino")
	if _, err := a.moveFileTo(destination, source); err == nil {
		t.Fatal("expected moving a stale file selection to fail")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination was created or could not be checked: %v", err)
	}
	if state := a.GetFileState(); !state.IsOpen || state.Path != newPath {
		t.Fatalf("current ledger changed: %+v", state)
	}
}

func TestMoveFileTo_OccupiedDestinationPreservesBothLedgers(t *testing.T) {
	isolateProfileConfig(t)
	a := newTestApp(t)
	t.Cleanup(func() { a.ServiceShutdown() })
	insertTestAccount(t, a, "Source account")
	previous := a.GetFileState()

	destination := newTestApp(t)
	insertTestAccount(t, destination, "Destination account")
	path := destination.GetFileState().Path
	destination.ServiceShutdown()

	if _, err := a.moveFileTo(path, a.db); err == nil || !strings.Contains(err.Error(), "Choose a different filename") {
		t.Fatalf("expected a destination collision message, got %v", err)
	}
	if state := a.GetFileState(); state != previous {
		t.Fatalf("active ledger = %+v, want %+v", state, previous)
	}
	accounts, err := a.ListAccounts()
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Source account" {
		t.Fatalf("source accounts = %v, err = %v", accounts, err)
	}
	reopened, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	accounts, err = reopened.ListAccounts()
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Destination account" {
		t.Fatalf("destination accounts = %v, err = %v", accounts, err)
	}
}

func isolateProfileConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
}

func TestServiceStartupReopensProfileAndImportsStatements(t *testing.T) {
	isolateProfileConfig(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "Pilot # ledger é 100%.kino")
	ledger := NewApp()
	if _, err := ledger.openPath(path, true); err != nil {
		t.Fatal(err)
	}
	id := insertTestAccount(t, ledger, "Fixture checking")
	insertTestTx(t, ledger, id, mustDate(2025, 1, 1), 1000, nil)
	if err := ledger.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}

	profile := NewApp()
	if err := profile.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = profile.ServiceShutdown() })
	if got := profile.GetFileState(); !got.IsOpen || got.IsNew || got.Path != path {
		t.Fatalf("reopened file = %+v", got)
	}
	for _, fixture := range []struct {
		name, text string
		importFile func(int64, string) (ImportResult, error)
	}{
		{"Coffee # debit é.csv", "Date,Description,Amount\n2025-01-15,Fixture cafe,-4.95\n", profile.importCSVFromPath},
		{"Payroll # credit é.qfx", `OFXHEADER:100
DATA:OFXSGML
VERSION:102

<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS>
<BANKACCTFROM><ACCTID>fixture-checking</BANKACCTFROM>
<BANKTRANLIST><STMTTRN><TRNTYPE>CREDIT
<DTPOSTED>20250116120000<TRNAMT>20.00<FITID>fixture-payroll<NAME>Fixture payroll
</STMTTRN></BANKTRANLIST>
</STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`, profile.importOFXFromPath},
	} {
		statement := filepath.Join(dir, fixture.name)
		if err := os.WriteFile(statement, []byte(fixture.text), 0600); err != nil {
			t.Fatal(err)
		}
		result, err := fixture.importFile(id, statement)
		if err != nil || result.Inserted != 1 || result.FileName != fixture.name {
			t.Fatalf("first import of %s = %+v, err = %v", fixture.name, result, err)
		}
		result, err = fixture.importFile(id, statement)
		if err != nil || result.Inserted != 0 || result.Skipped != 1 {
			t.Fatalf("repeat import of %s = %+v, err = %v", fixture.name, result, err)
		}
	}
	accounts, err := profile.ListAccounts()
	if err != nil || len(accounts) != 1 || accounts[0].BalanceCents != 2505 {
		t.Fatalf("account after imports = %+v, err = %v", accounts, err)
	}
}

func TestServiceStartupDoesNotRecreateMissingProfile(t *testing.T) {
	isolateProfileConfig(t)
	missing := filepath.Join(t.TempDir(), "moved away.kino")
	if err := saveLastFilePath(missing); err != nil {
		t.Fatal(err)
	}
	profile := NewApp()
	if err := profile.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = profile.ServiceShutdown() })
	if profile.GetFileState().IsOpen {
		t.Fatal("a missing MRU profile appeared open")
	}
	if _, err := profile.openPath(missing, false); err == nil {
		t.Fatal("opening a missing file did not fail")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("opening an existing profile created a missing file: %v", err)
	}
}

func TestCopyFileContents_CompetingCopiesOnlyOneCanClaimDestination(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "destination.kino")
	type result struct {
		content string
		err     error
	}
	results := make(chan result, 2)
	for _, content := range []string{"first ledger", "second ledger"} {
		src := filepath.Join(dir, content+".kino")
		if err := os.WriteFile(src, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		go func() {
			_, err := copyFileContents(src, dst)
			results <- result{content, err}
		}()
	}
	var winner string
	collisions := 0
	for range 2 {
		res := <-results
		if res.err == nil {
			winner = res.content
		} else if errors.Is(res.err, os.ErrExist) {
			collisions++
		} else {
			t.Fatal(res.err)
		}
	}
	got, err := os.ReadFile(dst)
	if err != nil || collisions != 1 || string(got) != winner {
		t.Fatalf("destination = %q, winner = %q, collisions = %d, err = %v", got, winner, collisions, err)
	}
}

func TestCompleteMove_RestoresSourceIfDestinationChangesAfterRetirement(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.kino")
	destination := filepath.Join(dir, "destination.kino")
	if err := os.WriteFile(source, []byte("source ledger"), 0600); err != nil {
		t.Fatal(err)
	}
	copied, err := copyFileContents(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyMoveDestination(destination, copied); err != nil {
		t.Fatal(err)
	}

	backup, err := retireMoveSource(source)
	if err != nil {
		t.Fatal(err)
	}

	// Keep the original destination inode allocated so the replacement has a distinct identity.
	if err := os.Rename(destination, filepath.Join(dir, "moved-away.kino")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("another ledger"), 0600); err != nil {
		t.Fatal(err)
	}
	if restored, err := completeMove(source, backup, destination, copied); err == nil || restored != source {
		t.Fatalf("expected destination replacement and restored source, got %s, %v", restored, err)
	}
	for path, want := range map[string]string{source: "source ledger", destination: "another ledger"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%s has content %q, want %q, err = %v", filepath.Base(path), data, want, err)
		}
	}
}
