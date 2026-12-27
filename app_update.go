package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	selfupdate "github.com/creativeprojects/go-selfupdate"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// version is injected at build time via -ldflags "-X main.version=x.y.z"
var version = "0.0.0-dev"

const repoSlug = "georgebuilds/kino"

// UpdateInfo is returned to the frontend.
type UpdateInfo struct {
	Available    bool   `json:"available"`
	Version      string `json:"version"`
	URL          string `json:"url"`
	ReleaseNotes string `json:"releaseNotes"`
}

const updateProgressEvent = "update:progress"

type UpdateProgress struct {
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
}

func init() {
	application.RegisterEvent[UpdateProgress](updateProgressEvent)
}

// GetAppVersion returns the version baked in at build time.
func (a *App) GetAppVersion() string { return version }

func newUpdater() (*selfupdate.Updater, error) {
	return selfupdate.NewUpdater(selfupdate.Config{
		Validator: &selfupdate.SHAValidator{},
	})
}

// CheckForUpdate queries GitHub Releases and reports any newer version.
// The release is cached on the App so ApplyUpdate can use it directly.
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	updater, err := newUpdater()
	if err != nil {
		return UpdateInfo{}, err
	}

	release, found, err := updater.DetectLatest(context.Background(), selfupdate.ParseSlug(repoSlug))
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("checking for updates: %w", err)
	}
	if !found || release.LessOrEqual(version) {
		a.mu.Lock()
		a.pendingRelease = nil
		a.mu.Unlock()
		return UpdateInfo{Available: false}, nil
	}

	a.mu.Lock()
	a.pendingRelease = release
	a.mu.Unlock()
	return UpdateInfo{
		Available:    true,
		Version:      release.Version(),
		URL:          release.URL,
		ReleaseNotes: release.ReleaseNotes,
	}, nil
}

// ApplyUpdate downloads and installs the latest release, then quits (or
// relaunches on macOS).
//
// Uses the release cached by CheckForUpdate when available so the version the
// user saw in the UI is exactly the one installed (no second DetectLatest call
// and no race with a release shipping between check and apply).
func (a *App) ApplyUpdate() error {
	if !a.updateMu.TryLock() {
		return fmt.Errorf("an update is already in progress")
	}
	defer a.updateMu.Unlock()

	updater, err := newUpdater()
	if err != nil {
		return err
	}

	a.mu.Lock()
	release := a.pendingRelease
	a.pendingRelease = nil // consume
	a.mu.Unlock()
	if release == nil {
		// Fallback path: called without a prior CheckForUpdate (shouldn't
		// happen via the UI, but handle it gracefully).
		var found bool
		release, found, err = updater.DetectLatest(context.Background(), selfupdate.ParseSlug(repoSlug))
		if err != nil {
			return fmt.Errorf("detecting release: %w", err)
		}
		if !found {
			return fmt.Errorf("no update found")
		}
	}

	if goruntime.GOOS == "darwin" {
		return a.applyMacOSUpdate(release)
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable: %w", err)
	}
	if err := updater.UpdateTo(context.Background(), release, exe); err != nil {
		return fmt.Errorf("applying update: %w", err)
	}
	a.desktop.Quit()
	return nil
}

// applyMacOSUpdate downloads the release zip, verifies its SHA-256 checksum,
// extracts the full app bundle, verifies its macOS code signature, replaces
// the installed bundle atomically, and relaunches.
func (a *App) applyMacOSUpdate(release *selfupdate.Release) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	// os.Executable() inside the bundle is e.g.
	// /Applications/kino.app/Contents/MacOS/kino — go up three levels.
	appBundle := filepath.Clean(filepath.Join(exe, "../../.."))
	if !strings.HasSuffix(appBundle, ".app") {
		// Dev mode (not inside a bundle) — open the releases page instead.
		return a.desktop.Browser.OpenURL(release.URL)
	}

	onProgress := func(downloaded, total int64) {
		pct := 0.0
		if total > 0 {
			pct = float64(downloaded) / float64(total) * 100
		}
		a.desktop.Event.Emit(updateProgressEvent, UpdateProgress{
			Downloaded: downloaded,
			Total:      total,
			Percent:    pct,
		})
	}
	if err := installMacOSUpdate(a.ctx, release, appBundle, onProgress); err != nil {
		return err
	}

	_ = macOSRelaunchCommand(appBundle).Start()
	a.desktop.Quit()
	return nil
}

func installMacOSUpdate(ctx context.Context, release *selfupdate.Release, appBundle string, onProgress func(int64, int64)) error {
	tmpDir, err := os.MkdirTemp("", "kino-update-*")
	if err != nil {
		return fmt.Errorf("creating temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "update.zip")
	if err := downloadFile(ctx, release.AssetURL, zipPath, onProgress); err != nil {
		return fmt.Errorf("downloading update: %w", err)
	}

	checksumURL := release.ValidationAssetURL
	if checksumURL == "" && release.AssetURL != "" {
		checksumURL = release.AssetURL + ".sha256"
	}
	if checksumURL == "" {
		return fmt.Errorf("verifying update: missing checksum URL")
	}
	if err := fetchAndVerifySHA256(ctx, checksumURL, zipPath, release.AssetName); err != nil {
		return fmt.Errorf("verifying update checksum: %w", err)
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := extractZip(zipPath, extractDir); err != nil {
		return fmt.Errorf("extracting update: %w", err)
	}

	newApp := filepath.Join(extractDir, "kino.app")
	if _, err := os.Stat(newApp); err != nil {
		return fmt.Errorf("kino.app not found in update archive")
	}

	if err := verifyMacOSCodeSignature(newApp); err != nil {
		return fmt.Errorf("verifying update signature: %w", err)
	}

	// Stage the new bundle next to the installed one so the final rename is
	// on the same filesystem (atomic).
	stageDir, err := os.MkdirTemp(filepath.Dir(appBundle), ".kino-update-*")
	if err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	staged := filepath.Join(stageDir, "new.app")
	// ditto preserves extended attributes and code signatures.
	if err := exec.Command("ditto", newApp, staged).Run(); err != nil {
		return fmt.Errorf("staging new bundle: %w", err)
	}

	backup := filepath.Join(stageDir, "previous.app")
	if err := os.Rename(appBundle, backup); err != nil {
		return fmt.Errorf("moving current app aside: %w", err)
	}
	if err := os.Rename(staged, appBundle); err != nil {
		if rerr := os.Rename(backup, appBundle); rerr != nil {
			keepStage = true
			return fmt.Errorf("update failed: %w; could not restore %s: %v", err, backup, rerr)
		}
		return fmt.Errorf("installing update: %w", err)
	}
	return nil
}

func macOSRelaunchCommand(appBundle string) *exec.Cmd {
	return exec.Command("open", "-n", "-a", appBundle)
}

func verifyMacOSCodeSignature(appPath string) error {
	cmd := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", appPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("codesign failed: %s: %w", msg, err)
		}
		return fmt.Errorf("codesign failed: %w", err)
	}
	return nil
}

// parseSHA256Checksum parses a standard sha256sum / shasum -a 256 file (or bare
// 64-character hex digest) and returns the expected 32-byte digest. If assetName
// is non-empty and the checksum file includes filenames, the filename must match.
func parseSHA256Checksum(data []byte, assetName string) ([]byte, error) {
	type entry struct {
		digest   []byte
		filename string
	}
	var entries []entry
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		hexPart := fields[0]
		if len(hexPart) != sha256.Size*2 {
			return nil, fmt.Errorf("invalid sha256 digest length %d", len(hexPart))
		}
		digest, err := hex.DecodeString(hexPart)
		if err != nil {
			return nil, fmt.Errorf("invalid sha256 hex: %w", err)
		}
		var name string
		if len(fields) >= 2 {
			name = strings.TrimPrefix(fields[1], "*")
		}
		entries = append(entries, entry{digest: digest, filename: name})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("empty checksum file")
	}

	if assetName != "" {
		wantBase := filepath.Base(assetName)
		for _, e := range entries {
			if e.filename != "" && (e.filename == assetName || filepath.Base(e.filename) == wantBase) {
				return e.digest, nil
			}
		}
		// Allow a single bare-hash line without filename.
		if len(entries) == 1 && entries[0].filename == "" {
			return entries[0].digest, nil
		}
		return nil, fmt.Errorf("no matching sha256 entry for %q", assetName)
	}

	return entries[0].digest, nil
}

func verifyFileSHA256(path string, expected []byte) error {
	if len(expected) != sha256.Size {
		return fmt.Errorf("expected digest must be %d bytes, got %d", sha256.Size, len(expected))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := h.Sum(nil)
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return fmt.Errorf("sha256 mismatch: expected %x, got %x", expected, actual)
	}
	return nil
}

func fetchAndVerifySHA256(ctx context.Context, checksumURL, filePath, assetName string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d downloading checksum", resp.StatusCode)
	}

	const maxChecksumSize = 64 << 10 // 64 KB
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumSize))
	if err != nil {
		return err
	}
	expected, err := parseSHA256Checksum(data, assetName)
	if err != nil {
		return err
	}
	return verifyFileSHA256(filePath, expected)
}

// progressReader wraps an io.Reader and calls onProgress after each read,
// throttled to once per integer-percent change.
type progressReader struct {
	r          io.Reader
	total      int64
	downloaded int64
	lastPct    int
	onProgress func(downloaded, total int64)
}

func (pr *progressReader) Read(b []byte) (int, error) {
	n, err := pr.r.Read(b)
	if n > 0 && pr.total > 0 {
		pr.downloaded += int64(n)
		newPct := int(float64(pr.downloaded) / float64(pr.total) * 100)
		if newPct != pr.lastPct {
			pr.lastPct = newPct
			pr.onProgress(pr.downloaded, pr.total)
		}
	}
	return n, err
}

func downloadFile(ctx context.Context, url, dst string, onProgress func(downloaded, total int64)) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d downloading asset", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()

	var src io.Reader = resp.Body
	if onProgress != nil {
		src = &progressReader{r: resp.Body, total: resp.ContentLength, onProgress: onProgress}
	}
	_, err = io.Copy(f, src)
	return err
}

func extractZip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	dstClean := filepath.Clean(dst) + string(os.PathSeparator)

	for _, f := range r.File {
		if f.Name == "" {
			continue
		}
		target := filepath.Join(dst, f.Name)
		// Reject path traversal.
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), dstClean) {
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		// Reject symlinks so archives cannot redirect writes outside dst.
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink not allowed in archive: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, f.Mode()); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		const maxFileSize = 200 << 20 // 200 MB
		lr := io.LimitReader(rc, maxFileSize+1)
		n, copyErr := io.Copy(out, lr)
		rc.Close()
		out.Close()
		if copyErr != nil {
			return copyErr
		}
		if n > maxFileSize {
			return fmt.Errorf("file %s exceeds maximum allowed size of 200 MB", f.Name)
		}
	}
	return nil
}
