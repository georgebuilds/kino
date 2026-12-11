package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	selfupdate "github.com/creativeprojects/go-selfupdate"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"kino/internal/db"
)

// App is the Wails application struct. All exported methods become callable
// from the Vue frontend via the generated bindings.
type App struct {
	mu            sync.RWMutex
	ctx           context.Context
	db            *db.DB
	pendingRelease *selfupdate.Release // cached by CheckForUpdate, consumed by ApplyUpdate
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Re-open the last used file automatically if one is recorded.
	last, _ := lastFilePath()
	if last != "" {
		if opened, err := db.Open(last); err == nil {
			a.mu.Lock()
			a.db = opened
			a.mu.Unlock()
		}
	}
}

func (a *App) shutdown(_ context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
}

// ─── File management ──────────────────────────────────────────────────────────

// FileState reports what the frontend needs to know about the current file.
type FileState struct {
	Path    string `json:"path"`
	IsOpen  bool   `json:"isOpen"`
	IsNew   bool   `json:"isNew"`
}

// GetFileState returns the current .kino file state.
func (a *App) GetFileState() FileState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.db == nil {
		return FileState{}
	}
	return FileState{Path: a.db.Path, IsOpen: true}
}

// CreateFile opens a save-file dialog so the user can choose where to create
// a new .kino database. Returns the chosen path on success.
func (a *App) CreateFile() (FileState, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Create Kino file",
		DefaultFilename: "My Finances.kino",
		Filters: []runtime.FileFilter{
			{DisplayName: "Kino files (*.kino)", Pattern: "*.kino"},
		},
	})
	if err != nil || path == "" {
		return FileState{}, err
	}

	return a.openPath(path, true)
}

// OpenFile opens a file-picker dialog so the user can open an existing .kino file.
func (a *App) OpenFile() (FileState, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open Kino file",
		Filters: []runtime.FileFilter{
			{DisplayName: "Kino files (*.kino)", Pattern: "*.kino"},
		},
	})
	if err != nil || path == "" {
		return FileState{}, err
	}

	return a.openPath(path, false)
}

// MoveFile lets the user relocate the current .kino file (e.g. into iCloud).
func (a *App) MoveFile() (FileState, error) {
	a.mu.RLock()
	if a.db == nil {
		a.mu.RUnlock()
		return FileState{}, fmt.Errorf("no file is open")
	}
	source := a.db
	defaultName := filepath.Base(source.Path)
	a.mu.RUnlock()

	newPath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Move Kino file",
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Kino files (*.kino)", Pattern: "*.kino"},
		},
	})
	if err != nil || newPath == "" {
		return FileState{}, err
	}

	return a.moveFileTo(newPath, source)
}

func (a *App) moveFileTo(newPath string, source *db.DB) (FileState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.db == nil {
		return FileState{}, fmt.Errorf("no file is open")
	}
	if a.db != source {
		return FileState{}, fmt.Errorf("the open Kino file changed while choosing a destination")
	}
	if filepath.Ext(newPath) != ".kino" {
		return FileState{}, fmt.Errorf("kino: file must have .kino extension")
	}

	oldPath := a.db.Path
	if filepath.Clean(oldPath) == filepath.Clean(newPath) {
		return FileState{Path: oldPath, IsOpen: true}, nil
	}

	// Flush all pending WAL frames into the main database file before closing
	// and renaming so no committed writes are left behind in a sidecar -wal file.
	if err := a.db.Checkpoint(); err != nil {
		return FileState{}, fmt.Errorf("move failed: %w", err)
	}
	if err := a.db.Close(); err != nil {
		if reopened, rerr := db.Open(oldPath); rerr == nil {
			a.db = reopened
		}
		return FileState{}, fmt.Errorf("move failed: close database: %w", err)
	}
	a.db = nil

	if err := os.Rename(oldPath, newPath); err != nil {
		if isCrossDeviceErr(err) {
			if cerr := copyFileContents(oldPath, newPath); cerr != nil {
				if reopened, rerr := db.Open(oldPath); rerr == nil {
					a.db = reopened
				}
				return FileState{}, fmt.Errorf("move failed: %w", cerr)
			}
			if rerr := os.Remove(oldPath); rerr != nil && a.ctx != nil {
				runtime.LogWarningf(a.ctx, "move: copied to %s but failed to remove %s: %v", newPath, oldPath, rerr)
			}
		} else {
			if reopened, rerr := db.Open(oldPath); rerr == nil {
				a.db = reopened
			}
			return FileState{}, fmt.Errorf("move failed: %w", err)
		}
	}

	opened, err := db.Open(newPath)
	if err != nil {
		return FileState{}, err
	}
	a.db = opened
	_ = saveLastFilePath(newPath)

	return FileState{Path: newPath, IsOpen: true}, nil
}

func isCrossDeviceErr(err error) bool {
	if errors.Is(err, syscall.EXDEV) {
		return true
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) && errors.Is(linkErr.Err, syscall.EXDEV) {
		return true
	}
	return false
}

func copyFileContents(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

// CloudFolderSuggestions returns paths to common cloud-synced folders that
// exist on this machine, so the UI can recommend them.
func (a *App) CloudFolderSuggestions() []CloudFolder {
	home, _ := os.UserHomeDir()

	candidates := []CloudFolder{
		{Name: "iCloud Drive", Path: filepath.Join(home, "Library/Mobile Documents/com~apple~CloudDocs")},
		{Name: "Dropbox",      Path: filepath.Join(home, "Dropbox")},
		{Name: "Google Drive", Path: filepath.Join(home, "Google Drive")},
		{Name: "Google Drive", Path: filepath.Join(home, "My Drive")},
		{Name: "OneDrive",     Path: filepath.Join(home, "OneDrive")},
		// Windows path for OneDrive
		{Name: "OneDrive", Path: filepath.Join(home, "OneDrive - Personal")},
	}

	var found []CloudFolder
	seen := map[string]bool{}

	// Proton Drive mounts via macOS File Provider at ~/Library/CloudStorage/ProtonDrive-<email>
	// and on Windows at ~/Proton Drive. Handle both.
	if matches, _ := filepath.Glob(filepath.Join(home, "Library/CloudStorage/ProtonDrive-*")); len(matches) > 0 {
		if !seen["Proton Drive"] {
			found = append(found, CloudFolder{Name: "Proton Drive", Path: matches[0]})
			seen["Proton Drive"] = true
		}
	}
	if p := filepath.Join(home, "Proton Drive"); !seen["Proton Drive"] {
		if _, err := os.Stat(p); err == nil {
			found = append(found, CloudFolder{Name: "Proton Drive", Path: p})
			seen["Proton Drive"] = true
		}
	}

	for _, c := range candidates {
		if seen[c.Name] {
			continue
		}
		if _, err := os.Stat(c.Path); err == nil {
			found = append(found, c)
			seen[c.Name] = true
		}
	}
	return found
}

type CloudFolder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ─── Internal helpers ─────────────────────────────────────────────────────────

// requireDB must be called while holding a.mu.
func (a *App) requireDB() error {
	if a.db == nil {
		return fmt.Errorf("no file open — create or open a .kino file first")
	}
	return nil
}

func (a *App) openPath(path string, isNew bool) (FileState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.db != nil && filepath.Clean(a.db.Path) == filepath.Clean(path) {
		return FileState{Path: a.db.Path, IsOpen: true, IsNew: isNew}, nil
	}
	opened, err := db.Open(path)
	if err != nil {
		return FileState{}, err
	}
	if a.db != nil {
		_ = a.db.Close()
	}
	a.db = opened
	_ = saveLastFilePath(path)

	return FileState{Path: path, IsOpen: true, IsNew: isNew}, nil
}

// lastFilePath persists the most-recently-used .kino path in the user config dir.
func lastFilePath() (string, error) {
	p, err := mruPath()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

func saveLastFilePath(path string) error {
	p, err := mruPath()
	if err != nil {
		return err
	}
	return os.WriteFile(p, []byte(path), 0600)
}

func mruPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(dir, "kino")
	if err := os.MkdirAll(d, 0700); err != nil {
		return "", err
	}
	return filepath.Join(d, "last_file"), nil
}
