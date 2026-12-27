package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	selfupdate "github.com/creativeprojects/go-selfupdate"
	"github.com/wailsapp/wails/v3/pkg/application"

	"kino/internal/db"
)

// App is the Kino service. Wails binds its RPC methods to the Vue frontend.
type App struct {
	mu             sync.RWMutex
	ctx            context.Context
	desktop        *application.App
	window         *application.WebviewWindow
	db             *db.DB
	updateMu       sync.Mutex
	pendingRelease *selfupdate.Release // cached by CheckForUpdate, consumed by ApplyUpdate
}

func NewApp() *App { return &App{} }

// ServiceStartup reopens the last used profile before Wails serves RPC calls.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx

	// Re-open the last used file automatically if one is recorded.
	last, _ := lastFilePath()
	if last != "" {
		if opened, err := db.OpenExisting(last); err == nil {
			a.mu.Lock()
			a.db = opened
			a.mu.Unlock()
		}
	}
	return nil
}

// ServiceShutdown closes the database when Wails shuts down.
func (a *App) ServiceShutdown() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db != nil {
		err := a.db.Close()
		a.db = nil
		return err
	}
	return nil
}

// ─── File management ──────────────────────────────────────────────────────────

// FileState reports what the frontend needs to know about the current file.
type FileState struct {
	Path   string `json:"path"`
	IsOpen bool   `json:"isOpen"`
	IsNew  bool   `json:"isNew"`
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
	path, err := a.saveFileDialog("Create Kino file", "My Finances.kino")
	if err != nil || path == "" {
		return FileState{}, err
	}

	return a.openPath(path, true)
}

// OpenFile opens a file-picker dialog so the user can open an existing .kino file.
func (a *App) OpenFile() (FileState, error) {
	path, err := a.openFileDialog("Open Kino file", "Kino files (*.kino)", "*.kino")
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

	newPath, err := a.saveFileDialog("Move Kino file", defaultName)
	if err != nil || newPath == "" {
		return FileState{}, err
	}

	return a.moveFileTo(newPath, source)
}

func (a *App) openFileDialog(title, label, pattern string) (string, error) {
	return a.desktop.Dialog.OpenFile().
		AttachToWindow(a.window).
		SetTitle(title).
		AddFilter(label, pattern).
		PromptForSingleSelection()
}

func (a *App) saveFileDialog(title, defaultName string) (string, error) {
	return a.desktop.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:                title,
		Filename:             defaultName,
		Window:               a.window,
		CanCreateDirectories: true,
		Filters:              []application.FileFilter{{DisplayName: "Kino files (*.kino)", Pattern: "*.kino"}},
	}).PromptForSingleSelection()
}

func (a *App) moveFileTo(newPath string, source *db.DB) (_ FileState, err error) {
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

	oldPath := source.Path
	reopenPath := oldPath

	// Flush the WAL before copying the main database file.
	if err := source.Checkpoint(); err != nil {
		return FileState{}, fmt.Errorf("move failed: %w", err)
	}
	a.db = nil
	defer func() {
		if a.db == nil {
			reopened, reopenErr := db.Open(reopenPath)
			a.db = reopened
			if reopenErr != nil {
				err = errors.Join(err, fmt.Errorf("reopening original file: %w", reopenErr))
			} else if reopenPath != oldPath {
				_ = saveLastFilePath(reopenPath)
			}
		}
	}()
	if err := source.Close(); err != nil {
		return FileState{}, fmt.Errorf("move failed: close database: %w", err)
	}

	copied, err := copyFileContents(oldPath, newPath)
	if errors.Is(err, os.ErrExist) {
		return FileState{}, errors.New("A file already exists at that location. Choose a different filename.")
	} else if err != nil {
		return FileState{}, fmt.Errorf("move failed: %w", err)
	}

	if err := verifyMoveDestination(newPath, copied); err != nil {
		return FileState{}, err
	}
	opened, err := db.Open(newPath)
	if err != nil {
		return FileState{}, fmt.Errorf("copied the ledger but could not open it at the destination: %w", err)
	}
	if err := verifyMoveDestination(newPath, copied); err != nil {
		_ = opened.Close()
		return FileState{}, err
	}
	backup, err := retireMoveSource(oldPath)
	if err != nil {
		_ = opened.Close()
		return FileState{}, fmt.Errorf("could not move the original ledger after copying it: %w", err)
	}
	reopenPath, err = completeMove(oldPath, backup, newPath, copied)
	if err != nil {
		_ = opened.Close()
		return FileState{}, err
	}
	a.db = opened
	_ = saveLastFilePath(newPath)

	return FileState{Path: newPath, IsOpen: true}, nil
}

// retireMoveSource hides the original without discarding its recovery copy.
func retireMoveSource(path string) (string, error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".kino-move-source-*")
	if err != nil {
		return "", err
	}
	backup := filepath.Join(dir, filepath.Base(path))
	if err := os.Rename(path, backup); err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	return backup, nil
}

func completeMove(original, backup, destination string, copied os.FileInfo) (string, error) {
	err := verifyMoveDestination(destination, copied)
	if err != nil {
		if restoreErr := publishFileNoReplace(backup, original); restoreErr != nil {
			return backup, errors.Join(err, fmt.Errorf("could not restore the original filename: %w; original ledger kept at %s", restoreErr, backup))
		}
	}
	_ = os.Remove(backup)
	_ = os.Remove(filepath.Dir(backup))
	return original, err
}

func verifyMoveDestination(path string, copied os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(copied, current) {
		return errors.New("The destination changed during the move. Choose a different filename.")
	}
	return nil
}

func copyFileContents(src, dst string) (os.FileInfo, error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer in.Close()

	// Stage next to the destination so publication stays on its filesystem.
	out, err := os.CreateTemp(filepath.Dir(dst), ".kino-move-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(out.Name())
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return nil, err
	}
	if err := out.Sync(); err != nil {
		return nil, err
	}
	copied, err := out.Stat()
	if err != nil {
		return nil, err
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	if err := publishFileNoReplace(out.Name(), dst); err != nil {
		return nil, err
	}
	return copied, nil
}

// CloudFolderSuggestions returns paths to common cloud-synced folders that
// exist on this machine, so the UI can recommend them. Return an empty slice
// when no folders match so the Wails binding receives [] instead of null.
func (a *App) CloudFolderSuggestions() []CloudFolder {
	home, _ := os.UserHomeDir()

	candidates := []CloudFolder{
		{Name: "iCloud Drive", Path: filepath.Join(home, "Library/Mobile Documents/com~apple~CloudDocs")},
		{Name: "Dropbox", Path: filepath.Join(home, "Dropbox")},
		{Name: "Google Drive", Path: filepath.Join(home, "Google Drive")},
		{Name: "Google Drive", Path: filepath.Join(home, "My Drive")},
		{Name: "OneDrive", Path: filepath.Join(home, "OneDrive")},
		// Windows path for OneDrive
		{Name: "OneDrive", Path: filepath.Join(home, "OneDrive - Personal")},
	}

	found := []CloudFolder{}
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
	open := db.OpenExisting
	if isNew {
		open = db.Open
	}
	opened, err := open(path)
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
