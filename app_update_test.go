package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ── GetAppVersion ─────────────────────────────────────────────────────────────

func TestGetAppVersion_ReturnsVersionVar(t *testing.T) {
	a := &App{}
	if got := a.GetAppVersion(); got != version {
		t.Errorf("GetAppVersion() = %q, want %q (version var)", got, version)
	}
}

// ── downloadFile ──────────────────────────────────────────────────────────────

func TestDownloadFile_WritesBodyToDisk(t *testing.T) {
	want := []byte("binary payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(want)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "out")
	if err := downloadFile(context.Background(), srv.URL, dst, nil); err != nil {
		t.Fatalf("downloadFile: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("content = %q, want %q", got, want)
	}
}

func TestDownloadFile_Non200_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	err := downloadFile(context.Background(), srv.URL, filepath.Join(t.TempDir(), "out"), nil)
	if err == nil {
		t.Error("expected error for 404 response")
	}
}

func TestDownloadFile_ConnectionRefused_Errors(t *testing.T) {
	// Start a server then immediately close it so the URL is valid but refuses connections.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	url := srv.URL
	srv.Close()

	err := downloadFile(context.Background(), url, filepath.Join(t.TempDir(), "out"), nil)
	if err == nil {
		t.Error("expected error for refused connection")
	}
}

// ── extractZip ────────────────────────────────────────────────────────────────

// makeZip writes a zip archive at path containing the given name→content entries.
func makeZip(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("makeZip create: %v", err)
	}
	defer f.Close()

	w := zip.NewWriter(f)
	for name, content := range entries {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.SetMode(0755)
		entry, err := w.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("makeZip entry %q: %v", name, err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatalf("makeZip write %q: %v", name, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("makeZip close: %v", err)
	}
}

func TestExtractZip_ExtractsFilesWithContent(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "update.zip")
	makeZip(t, zipPath, map[string][]byte{
		"kino.app/Contents/MacOS/kino": []byte("binary"),
		"kino.app/Contents/Info.plist": []byte("<plist/>"),
	})

	dst := filepath.Join(dir, "extracted")
	if err := extractZip(zipPath, dst); err != nil {
		t.Fatalf("extractZip: %v", err)
	}

	for path, want := range map[string]string{
		"kino.app/Contents/MacOS/kino": "binary",
		"kino.app/Contents/Info.plist": "<plist/>",
	} {
		got, err := os.ReadFile(filepath.Join(dst, path))
		if err != nil {
			t.Errorf("read %s: %v", path, err)
			continue
		}
		if string(got) != want {
			t.Errorf("%s: content = %q, want %q", path, got, want)
		}
	}
}

func TestExtractZip_PreservesExecutableBit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable mode bits are unavailable on Windows")
	}
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "update.zip")
	makeZip(t, zipPath, map[string][]byte{
		"kino.app/Contents/MacOS/kino": []byte("binary"),
	})

	dst := filepath.Join(dir, "extracted")
	if err := extractZip(zipPath, dst); err != nil {
		t.Fatalf("extractZip: %v", err)
	}

	info, err := os.Stat(filepath.Join(dst, "kino.app/Contents/MacOS/kino"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode()&0111 == 0 {
		t.Errorf("executable bit not set: mode = %v", info.Mode())
	}
}

func TestExtractZip_PathTraversal_Rejected(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")

	// Craft a zip with a path-traversal entry by hand.
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	e, _ := w.Create("../../../etc/passwd")
	e.Write([]byte("rooted"))
	w.Close()
	if err := os.WriteFile(zipPath, buf.Bytes(), 0600); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	err := extractZip(zipPath, filepath.Join(dir, "extracted"))
	if err == nil {
		t.Error("expected error for path-traversal entry in archive")
	}
}

func TestExtractZip_CorruptArchive_Errors(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "corrupt.zip")
	if err := os.WriteFile(zipPath, []byte("this is not a zip file"), 0600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := extractZip(zipPath, filepath.Join(dir, "out")); err == nil {
		t.Error("expected error for corrupt archive")
	}
}

func TestExtractZip_EmptyArchive_NoError(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "empty.zip")
	makeZip(t, zipPath, nil)
	if err := extractZip(zipPath, filepath.Join(dir, "out")); err != nil {
		t.Errorf("empty archive: unexpected error: %v", err)
	}
}

func TestExtractZip_Symlink_Rejected(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "symlink.zip")

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "kino.app/Contents/MacOS/link", Method: zip.Store}
	hdr.SetMode(os.ModeSymlink | 0777)
	entry, err := w.CreateHeader(hdr)
	if err != nil {
		t.Fatalf("CreateHeader: %v", err)
	}
	if _, err := entry.Write([]byte("/etc/passwd")); err != nil {
		t.Fatalf("Write symlink target: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close zip: %v", err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	err = extractZip(zipPath, filepath.Join(dir, "extracted"))
	if err == nil {
		t.Fatal("expected error for symlink entry in archive, got nil")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Errorf("error %q should mention symlink", err)
	}
}

// ── SHA-256 verification helpers ──────────────────────────────────────────────

func TestNewUpdater_ConfiguresValidator(t *testing.T) {
	u, err := newUpdater()
	if err != nil {
		t.Fatalf("newUpdater: %v", err)
	}
	if u == nil {
		t.Fatal("newUpdater returned nil updater")
	}
}

func TestParseSHA256Checksum_Variants(t *testing.T) {
	raw := sha256.Sum256([]byte("hello kino"))
	hexDigest := hex.EncodeToString(raw[:])

	t.Run("shasum format matching filename", func(t *testing.T) {
		got, err := parseSHA256Checksum([]byte(hexDigest+"  kino-v0.2.0-darwin-arm64.zip\n"), "kino-v0.2.0-darwin-arm64.zip")
		if err != nil {
			t.Fatalf("parseSHA256Checksum: %v", err)
		}
		if !bytes.Equal(got, raw[:]) {
			t.Errorf("digest = %x, want %x", got, raw)
		}
	})

	t.Run("binary mode asterisk filename", func(t *testing.T) {
		got, err := parseSHA256Checksum([]byte(hexDigest+" *kino-v0.2.0-darwin-arm64.zip\n"), "kino-v0.2.0-darwin-arm64.zip")
		if err != nil {
			t.Fatalf("parseSHA256Checksum: %v", err)
		}
		if !bytes.Equal(got, raw[:]) {
			t.Errorf("digest = %x, want %x", got, raw)
		}
	})

	t.Run("bare digest without filename", func(t *testing.T) {
		got, err := parseSHA256Checksum([]byte(hexDigest+"\n"), "kino-v0.2.0-darwin-arm64.zip")
		if err != nil {
			t.Fatalf("parseSHA256Checksum: %v", err)
		}
		if !bytes.Equal(got, raw[:]) {
			t.Errorf("digest = %x, want %x", got, raw)
		}
	})

	t.Run("multiline checksums selects matching asset", func(t *testing.T) {
		other := sha256.Sum256([]byte("other"))
		body := fmt.Sprintf("%x  kino-v0.2.0-linux-amd64.tar.gz\n%s  kino-v0.2.0-darwin-arm64.zip\n", other, hexDigest)
		got, err := parseSHA256Checksum([]byte(body), "kino-v0.2.0-darwin-arm64.zip")
		if err != nil {
			t.Fatalf("parseSHA256Checksum: %v", err)
		}
		if !bytes.Equal(got, raw[:]) {
			t.Errorf("digest = %x, want %x", got, raw)
		}
	})

	t.Run("filename mismatch rejected", func(t *testing.T) {
		_, err := parseSHA256Checksum([]byte(hexDigest+"  different-file.zip\n"), "kino-v0.2.0-darwin-arm64.zip")
		if err == nil {
			t.Fatal("expected error for mismatched filename")
		}
	})

	t.Run("invalid digest length rejected", func(t *testing.T) {
		_, err := parseSHA256Checksum([]byte("deadbeef  kino.zip\n"), "kino.zip")
		if err == nil {
			t.Fatal("expected error for short digest")
		}
	})

	t.Run("empty file rejected", func(t *testing.T) {
		_, err := parseSHA256Checksum([]byte("   \n"), "kino.zip")
		if err == nil {
			t.Fatal("expected error for empty checksum file")
		}
	})
}

func TestFetchAndVerifySHA256(t *testing.T) {
	payload := []byte("signed release archive bytes")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	filePath := filepath.Join(t.TempDir(), "kino-v0.2.0-darwin-arm64.zip")
	if err := os.WriteFile(filePath, payload, 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	t.Run("matching checksum succeeds", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, "%s  kino-v0.2.0-darwin-arm64.zip\n", hexSum)
		}))
		defer srv.Close()

		if err := fetchAndVerifySHA256(context.Background(), srv.URL, filePath, "kino-v0.2.0-darwin-arm64.zip"); err != nil {
			t.Fatalf("fetchAndVerifySHA256: %v", err)
		}
	})

	t.Run("mismatched checksum fails", func(t *testing.T) {
		wrong := strings.Repeat("0", 64)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, "%s  kino-v0.2.0-darwin-arm64.zip\n", wrong)
		}))
		defer srv.Close()

		err := fetchAndVerifySHA256(context.Background(), srv.URL, filePath, "kino-v0.2.0-darwin-arm64.zip")
		if err == nil {
			t.Fatal("expected checksum mismatch error, got nil")
		}
		if !strings.Contains(err.Error(), "sha256 mismatch") {
			t.Errorf("error %q should mention sha256 mismatch", err)
		}
	})

	t.Run("missing checksum asset fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "not found", http.StatusNotFound)
		}))
		defer srv.Close()

		if err := fetchAndVerifySHA256(context.Background(), srv.URL, filePath, "kino-v0.2.0-darwin-arm64.zip"); err == nil {
			t.Fatal("expected HTTP 404 error, got nil")
		}
	})
}

func TestMacOSRelaunchCommand_UsesNewInstanceFlag(t *testing.T) {
	cmd := macOSRelaunchCommand("/Applications/kino.app")
	want := []string{"open", "-n", "-a", "/Applications/kino.app"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, want)
	}
	for i := range want {
		if cmd.Args[i] != want[i] {
			t.Errorf("cmd.Args[%d] = %q, want %q", i, cmd.Args[i], want[i])
		}
	}
}

func TestApplyUpdateRejectsOverlappingInstall(t *testing.T) {
	app := NewApp()
	app.updateMu.Lock()
	defer app.updateMu.Unlock()

	if err := app.ApplyUpdate(); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("overlapping install error = %v", err)
	}
}
