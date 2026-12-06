#!/bin/sh
#
# Bootstrap a git worktree for kino.
#
# - Checks for the Go toolchain on PATH (plus /usr/local/go/bin and $HOME/.local/bin).
# - Ensures shared Go cache directories (GOMODCACHE / GOCACHE) exist so sibling
#   worktrees reuse downloaded modules and compiled build artifacts, and runs
#   `go mod download` when `go` is available (logging a warning and continuing
#   with exit 0 when `go` is absent).
# - Hydrates frontend/node_modules via lockfile-verified hardlink/clone from the
#   primary checkout or a shared npm cache (`npm ci --prefer-offline`).
# - Ensures a minimal frontend/dist placeholder exists for `//go:embed`.
#
# Environment overrides:
#   KINO_NPM_CACHE_DIR    Shared npm cache directory
#                         (default: ${NPM_CONFIG_CACHE:-${XDG_CACHE_HOME:-~/.cache}/kino/npm}).
#   KINO_SKIP_FRONTEND=1  Skip frontend/node_modules hydration.

set -eu

REPO_ROOT="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)"
cd "$REPO_ROOT"

# Append common Go/user install locations without shadowing version managers.
for candidate_dir in /usr/local/go/bin "${HOME:-}/.local/bin" "${HOME:-}/go/bin"; do
	if [ -n "$candidate_dir" ] && [ -d "$candidate_dir" ]; then
		case ":$PATH:" in
			*":$candidate_dir:"*) ;;
			*) PATH="$PATH:$candidate_dir" ;;
		esac
	fi
done
export PATH

default_gocache() {
	if [ "$(uname -s)" = "Darwin" ]; then
		printf '%s\n' "${HOME:-/tmp}/Library/Caches/go-build"
	else
		printf '%s\n' "${XDG_CACHE_HOME:-${HOME:-/tmp}/.cache}/go-build"
	fi
}

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{ print $1 }'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{ print $1 }'
	elif command -v openssl >/dev/null 2>&1; then
		openssl dgst -sha256 "$1" | awk '{ print $NF }'
	else
		return 1
	fi
}

find_primary_worktree() {
	git worktree list --porcelain 2>/dev/null | sed -n 's/^worktree //p' | head -n 1 || true
}

setup_go() {
	if command -v go >/dev/null 2>&1; then
		gomodcache_dir="${GOMODCACHE:-$(go env GOMODCACHE 2>/dev/null || true)}"
		gocache_dir="${GOCACHE:-$(go env GOCACHE 2>/dev/null || true)}"

		if [ -n "$gomodcache_dir" ] && [ "$gomodcache_dir" != "off" ]; then
			mkdir -p "$gomodcache_dir"
			export GOMODCACHE="$gomodcache_dir"
		fi

		if [ -n "$gocache_dir" ] && [ "$gocache_dir" != "off" ]; then
			mkdir -p "$gocache_dir"
			export GOCACHE="$gocache_dir"
		fi

		printf 'kino worktree bootstrap: %s\n' "$(go version)"
		printf '  GOMODCACHE=%s\n' "${gomodcache_dir:-<default>}"
		printf '  GOCACHE=%s\n' "${gocache_dir:-<default>}"

		if [ -f "$REPO_ROOT/go.mod" ]; then
			go mod download
		fi
		return 0
	fi

	gocache_dir="${GOCACHE:-$(default_gocache)}"
	gopath_dir="${GOPATH:-${HOME:-/tmp}/go}"
	gomodcache_dir="${GOMODCACHE:-$gopath_dir/pkg/mod}"

	if [ -n "$gocache_dir" ] && [ "$gocache_dir" != "off" ]; then
		mkdir -p "$gocache_dir"
	fi
	if [ -n "$gomodcache_dir" ] && [ "$gomodcache_dir" != "off" ]; then
		mkdir -p "$gomodcache_dir"
	fi

	printf 'warning: go toolchain not found (checked PATH, /usr/local/go/bin, %s/.local/bin); shared Go cache dirs prepared, skipping go mod download.\n' "${HOME:-~}" >&2
}

hydrate_frontend() {
	[ "${KINO_SKIP_FRONTEND:-0}" = "1" ] && return 0

	frontend_dir="$REPO_ROOT/frontend"
	lockfile="$frontend_dir/package-lock.json"
	target_modules="$frontend_dir/node_modules"

	[ -f "$lockfile" ] || return 0

	if [ -d "$target_modules" ] && [ -n "$(ls -A "$target_modules" 2>/dev/null || true)" ]; then
		printf 'kino worktree bootstrap: frontend/node_modules already present.\n'
		return 0
	fi

	if [ -d "$target_modules" ]; then
		rmdir "$target_modules" 2>/dev/null || true
	fi

	primary_root="$(find_primary_worktree)"
	if [ -n "$primary_root" ] && [ "$primary_root" != "$REPO_ROOT" ] \
		&& [ -d "$primary_root/frontend/node_modules" ] \
		&& [ -n "$(ls -A "$primary_root/frontend/node_modules" 2>/dev/null || true)" ] \
		&& [ -f "$primary_root/frontend/package-lock.json" ]; then
		src_hash="$(sha256_file "$primary_root/frontend/package-lock.json" || true)"
		dst_hash="$(sha256_file "$lockfile" || true)"
		if [ -n "$src_hash" ] && [ "$src_hash" = "$dst_hash" ]; then
			tmp_modules="$frontend_dir/.node_modules.tmp.$$"
			rm -rf -- "$tmp_modules"
			if cp -al "$primary_root/frontend/node_modules" "$tmp_modules" 2>/dev/null; then
				mv -- "$tmp_modules" "$target_modules"
				printf 'kino worktree bootstrap: hardlinked frontend/node_modules from %s\n' "$primary_root"
				return 0
			fi
			rm -rf -- "$tmp_modules"
			if cp -Rc "$primary_root/frontend/node_modules" "$tmp_modules" 2>/dev/null; then
				mv -- "$tmp_modules" "$target_modules"
				printf 'kino worktree bootstrap: cloned frontend/node_modules from %s\n' "$primary_root"
				return 0
			fi
			rm -rf -- "$tmp_modules"
		fi
	fi

	if command -v npm >/dev/null 2>&1; then
		npm_cache="${KINO_NPM_CACHE_DIR:-${NPM_CONFIG_CACHE:-${XDG_CACHE_HOME:-${HOME:-/tmp}/.cache}/kino/npm}}"
		mkdir -p "$npm_cache"
		npm --prefix "$frontend_dir" ci --prefer-offline --no-audit --no-fund --cache "$npm_cache"
		printf 'kino worktree bootstrap: installed frontend/node_modules via shared cache (%s)\n' "$npm_cache"
	else
		printf 'warning: npm not found on PATH; skipping frontend/node_modules hydration.\n' >&2
	fi
}

ensure_embed_placeholder() {
	dist_dir="$REPO_ROOT/frontend/dist"
	if [ ! -d "$dist_dir" ] || [ -z "$(ls -A "$dist_dir" 2>/dev/null || true)" ]; then
		mkdir -p "$dist_dir"
		: > "$dist_dir/index.html"
		printf 'kino worktree bootstrap: created frontend/dist placeholder for go:embed.\n'
	fi
}

setup_go
hydrate_frontend
ensure_embed_placeholder

printf 'kino worktree bootstrap complete.\n'
