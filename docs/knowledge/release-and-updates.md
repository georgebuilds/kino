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

## Release Pipeline (`.github/workflows/release.yml`)

- **Least-privilege permissions:** Workflow top-level permissions are `contents: read`; only the final `release` job requests `contents: write` to create the GitHub Release and upload artifacts.
- **Aligned toolchains:** All platform build jobs pin Go via `go.mod` (`1.26.0`), Node `22`, and Wails CLI `v2.17.1` (matching `github.com/wailsapp/wails/v2` in `go.mod`).
- **Platform builds:**
  - **macOS (`macos-15`, `darwin/arm64`):** Built with `wails build`, archived via `ditto`, and paired with a `.sha256` file. When `sign_mac` is enabled (the default), the workflow attempts Developer ID signing (`--options runtime --timestamp`), notarization via `notarytool`, and stapling via `stapler`; if `sign_mac` is `false` or any signing or notarization step fails (for example, missing secrets, an expired certificate, or an inactive Apple Developer membership), it falls back to ad-hoc signing (`codesign --force --deep --sign -`), outputs `mac_signed=false`, and includes `xattr -cr /Applications/kino.app` instructions in the release notes.
  - **Linux (`ubuntu-24.04`, `linux/amd64`):** Built against `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` with `-tags webkit2_41`, archived as `.tar.gz`, and paired with a `.sha256` file.
  - **Windows (`windows-2022`, `windows/amd64`):** Built with `wails build`, zipped with `7z`, and paired with a `.sha256` file.
- **Empty-release guard:** Before creating a GitHub Release, the `release` job checks that every succeeded platform job produced files under `artifacts/<platform>/` and aborts instead of publishing a release with zero assets.

## In-App Auto-Updater (`app_update.go`)

- **Checksum verification (all platforms):** `newUpdater()` configures `selfupdate.SHAValidator{}` so `go-selfupdate` resolves `<asset>.sha256` during `DetectLatest` and validates the SHA-256 digest before replacing the binary on Linux and Windows.
- **macOS bundle verification (`applyMacOSUpdate`):**
  1. Downloads the release `.zip` archive to a temporary directory.
  2. Fetches the matching `.sha256` checksum asset (`fetchAndVerifySHA256`), validates filename agreement and 32-byte digest with constant-time comparison, and aborts before extraction on any mismatch.
  3. Extracts the archive with `extractZip`, rejecting path traversal, files over 200 MB, and any symlink entry (`f.Mode()&os.ModeSymlink != 0`).
  4. Runs `/usr/bin/codesign --verify --deep --strict` on the extracted `kino.app` bundle (satisfied by both Developer ID and ad-hoc signatures) before staging with `ditto`, atomically swapping the installed `.app`, and relaunching with `open -n -a <appBundle>` prior to quitting so macOS LaunchServices starts a fresh instance.

## Static Landing Site and CI Hygiene

- **GitHub Pages isolation:** Static landing assets (`landing/index.html`, `landing/llms.txt`, mascot/OG images, favicon) live in `landing/` and deploy via `.github/workflows/pages.yml`, keeping internal repository docs under `docs/knowledge/` separate from public Pages artifacts.
- **Landing downloads:** The site names the reviewed release and links directly to its three archives, SHA-256 sidecars, and tagged notes. It also links to the latest release. When updating the featured tag, verify anonymous downloads against the sidecars and align platform instructions in the README and `llms.txt`.
- **CI gates:** Pull requests targeting main and pushes to main validate the OKF bundle and repository-relative links in AGENTS.md and README.md. When the complete change modifies only the existing regular, nonempty UTF-8 root README, the required backend and frontend jobs report the documentation result. All other changes and manual runs execute Go vet, build, race tests and coverage, plus frontend Vitest coverage, typechecking and Vite build. Both coverage reports upload to Codecov on the full path.
- **Dependabot (`.github/dependabot.yml`):** Weekly grouped updates for `gomod`, `github-actions`, and `/frontend` `npm` (restricted to minor/patch updates with `typescript` major bumps ignored to avoid breaking `vue-tsc`).

## Related

- [Architecture](architecture.md)
- [Storage and Budget Math](storage.md)
