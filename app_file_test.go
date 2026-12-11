package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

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

	if err := copyFileContents(src, dst); err != nil {
		t.Fatalf("copyFileContents: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("dst content = %q, want %q", string(got), "hello")
	}

	// Calling again should succeed because dst is overwritten (O_TRUNC)
	if err := copyFileContents(src, dst); err != nil {
		t.Errorf("second copyFileContents to same dst should succeed: %v", err)
	}
}

func TestCopyFileContents_DestExists_Overwrites(t *testing.T) {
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

	if err := copyFileContents(src, dst); err != nil {
		t.Fatalf("copyFileContents should overwrite existing dst: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != "new content" {
		t.Errorf("dst content = %q, want %q", string(got), "new content")
	}
}

func TestCopyFileContents_MissingSource_Errors(t *testing.T) {
	dir := t.TempDir()
	err := copyFileContents(filepath.Join(dir, "nonexistent.txt"), filepath.Join(dir, "dst.txt"))
	if err == nil {
		t.Error("expected error for missing source")
	}
}

func TestIsCrossDeviceErr_DirectEXDEV(t *testing.T) {
	if !isCrossDeviceErr(syscall.EXDEV) {
		t.Error("isCrossDeviceErr(syscall.EXDEV) should be true")
	}
}

func TestIsCrossDeviceErr_WrappedInLinkError(t *testing.T) {
	linkErr := &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EXDEV}
	if !isCrossDeviceErr(linkErr) {
		t.Error("isCrossDeviceErr(&LinkError{EXDEV}) should be true")
	}
}

func TestIsCrossDeviceErr_OtherError_False(t *testing.T) {
	if isCrossDeviceErr(io.EOF) {
		t.Error("isCrossDeviceErr(io.EOF) should be false")
	}
	if isCrossDeviceErr(nil) {
		t.Error("isCrossDeviceErr(nil) should be false")
	}
}

func TestSaveAndLoadLastFilePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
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

func TestOpenPath_NewFile_ReturnsOpenState(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // keep saveLastFilePath side-effect isolated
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
	t.Setenv("HOME", t.TempDir()) // isolate saveLastFilePath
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
	configDir := t.TempDir()
	t.Setenv("HOME", configDir)
	t.Setenv("XDG_CONFIG_HOME", configDir)
	a := newTestApp(t)
	source := a.db
	newPath := filepath.Join(t.TempDir(), "current.kino")
	if _, err := a.openPath(newPath, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.shutdown(nil) })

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
