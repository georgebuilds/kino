---
type: "operations"
title: "Releases and Auto-Updates"
tags: ["releases", "security", "selfupdate", "github-actions", "pages"]
status: "stable"
generated:
  by: "human:george"
  at: "2026-12-15T00:00:00Z"
---

# Releases and Auto-Updates

`kino` ships desktop binaries through GitHub Actions (`.github/workflows/release.yml`), verifies downloads inside the in-app updater (`app_update.go`), and publishes its static landing site from `landing/` via `.github/workflows/pages.yml`.

## Release Pipeline

`.github/workflows/release.yml` runs on manual dispatch from main. It calls `.github/workflows/package.yml`, which also produces native artifacts in CI. Selected platforms must pass package verification before publication. Only the final job has write access to Releases. It runs `scripts/stage-release.sh` to verify and publish the archive and checksum sidecar for each selected platform at the dispatch commit. PR CI runs the same script in dry-run mode to check the downloads, default Markdown notes, custom notes, and rejection of a corrupt sidecar.

| Target | Native runner | Archive contents |
| --- | --- | --- |
| macOS arm64 | `macos-15` | `kino.app` in `kino-vVERSION-darwin-arm64.zip` |
| Linux amd64 | `ubuntu-24.04` | `kino` in `kino-vVERSION-linux-amd64.tar.gz` |
| Windows amd64 | `windows-2025` | `kino.exe` in `kino-vVERSION-windows-amd64.zip` |

The package workflow uses Go 1.26.12, Node 22, and the Wails generator pinned by `go.mod`. Linux links GTK 3 and WebKitGTK 4.1 using `-tags gtk3`. macOS sets Monterey (12.0) in the plist and the Mach-O deployment target, ad-hoc signs the bundle, and archives it with `ditto`. The release notes include the Gatekeeper quarantine removal command. Windows generates native resources and ships an unsigned GUI executable with a checksum sidecar.

The CI matrix also builds with Go 1.27.5 after archiving the Go 1.26 packages. Go 1.27 requires macOS 13 or later. [Go 1.27 release notes](https://go.dev/doc/go1.27#ports)

## In-App Auto-Updater (`app_update.go`)

- **Checksum verification (all platforms):** `newUpdater()` configures `selfupdate.SHAValidator{}` so `go-selfupdate` resolves `<asset>.sha256` during `DetectLatest` and validates the SHA-256 digest before replacing the binary on Linux and Windows.
- **macOS bundle verification (`applyMacOSUpdate`):**
  1. Downloads the release `.zip` archive to a temporary directory.
  2. Fetches the matching `.sha256` checksum asset (`fetchAndVerifySHA256`), validates filename agreement and 32-byte digest with constant-time comparison, and aborts before extraction on any mismatch.
  3. Extracts the archive with `extractZip`, rejecting path traversal, files over 200 MB, and any symlink entry (`f.Mode()&os.ModeSymlink != 0`).
  4. Runs `/usr/bin/codesign --verify --deep --strict` on the extracted `kino.app` bundle (satisfied by both Developer ID and ad-hoc signatures) before using `ditto` and staging the old and new bundles in a private sibling directory for same-filesystem rename and rollback, and relaunching with `open -n -a <appBundle>` prior to quitting so macOS LaunchServices starts a fresh instance.

## Static Landing Site and CI Hygiene

- **GitHub Pages isolation:** Static landing assets (`landing/index.html`, `landing/llms.txt`, mascot/OG images, favicon) live in `landing/` and deploy via `.github/workflows/pages.yml`, keeping internal repository docs under `docs/knowledge/` separate from public Pages artifacts.
- **Landing downloads:** The site names the reviewed release and links directly to its three archives, SHA-256 sidecars, and tagged notes. It also links to the latest release. When updating the featured tag, verify anonymous downloads against the sidecars and align platform instructions in the README and `llms.txt`.
- **CI gates:** Pull requests targeting main and pushes to main validate the OKF bundle and repository-relative links in AGENTS.md and README.md. When the complete change modifies only the existing regular, nonempty UTF-8 root README, the required backend and frontend jobs report the documentation result. All other changes and manual runs execute Go vet, build, race tests and coverage, plus frontend Vitest coverage, typechecking and Vite build. Both coverage reports upload to Codecov on the full path.
- **Dependabot (`.github/dependabot.yml`):** Weekly grouped updates for `gomod`, `github-actions`, and `/frontend` `npm` (restricted to minor/patch updates with `typescript` major bumps ignored to avoid breaking `vue-tsc`).

## Related

- [Architecture](architecture.md)
- [Wails migration checklist](wails-migration.md)
- [Storage and Budget Math](storage.md)
