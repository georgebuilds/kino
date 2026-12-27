# Desktop build assets

`appicon.png` is embedded by the application and used to generate the macOS bundle icon. The plist template in `darwin/` supplies the application identity, release version and deployment target. The templates in `windows/` supply the PE version resource and DPI-aware manifest alongside the ICO file.

Run `wails3 build` from the repository root after bootstrapping the worktree. Outputs go under `build/bin/`. See the [release pipeline](../docs/knowledge/release-and-updates.md) for the archive formats and CI checks.
