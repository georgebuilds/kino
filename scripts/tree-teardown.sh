#!/bin/sh
#
# Tear down worktree-local build and test artifacts for kino while preserving
# shared Go (GOMODCACHE / GOCACHE) and npm caches for sibling worktrees.

set -eu

REPO_ROOT="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)"
cd "$REPO_ROOT"

# Remove worktree-local frontend dependencies and built assets.
rm -rf -- "$REPO_ROOT/frontend/node_modules" "$REPO_ROOT/frontend/dist"
for tmp_dir in "$REPO_ROOT"/frontend/.node_modules.tmp.*; do
	if [ -e "$tmp_dir" ] || [ -L "$tmp_dir" ]; then
		rm -rf -- "$tmp_dir"
	fi
done

# Remove worktree-local Wails / Go build outputs.
rm -rf -- "$REPO_ROOT/build/bin" "$REPO_ROOT/release"
rm -f -- "$REPO_ROOT/kino" "$REPO_ROOT/kino.exe" "$REPO_ROOT"/kino_windows_*.syso

# Remove worktree-local test coverage artifacts.
rm -f -- "$REPO_ROOT/coverage.txt" "$REPO_ROOT/coverage.html"
find "$REPO_ROOT" -path "$REPO_ROOT/.git" -prune -o \( -type f -o -type l \) -name '*.out' -exec rm -f -- {} +

printf 'kino worktree teardown complete (shared Go and npm caches preserved).\n'
