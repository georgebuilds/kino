#!/usr/bin/env bash
set -euo pipefail

mode="${1:?usage: bash scripts/stage-release.sh --dry-run|--publish VERSION ARTIFACT_DIR PLATFORM...}"
version="${2:?missing version}"
directory="${3:?missing artifact directory}"
shift 3
[[ "$mode" == --dry-run || "$mode" == --publish ]]
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]

tag="v$version"
assets=()
body="Local-first personal finance desktop app."$'\n'
for platform in "$@"; do
    case "$platform" in
        mac)
            archive="kino-$tag-darwin-arm64.zip"
            body+=$'\n## macOS (Apple Silicon)\n\n'
            body+="Unzip \`$archive\` and drag the ad-hoc signed app into /Applications."$'\n'
            body+='Before first launch, run `xattr -cr /Applications/kino.app`.'
            ;;
        linux)
            archive="kino-$tag-linux-amd64.tar.gz"
            body+=$'\n## Linux (x86_64)\n\n'
            body+="Extract \`$archive\` and run \`./kino\`. Requires GTK 3 and WebKitGTK 4.1."
            ;;
        windows)
            archive="kino-$tag-windows-amd64.zip"
            body+=$'\n## Windows (x64)\n\n'
            body+="Unzip \`$archive\` and open \`kino.exe\`. Requires WebView2. Windows SmartScreen may prompt for the unsigned build."
            ;;
        *)
            echo "Unknown release platform: $platform" >&2
            exit 1
            ;;
    esac
    body+=$'\n'
    folder="$directory/$platform"
    # Git Bash writes the binary-mode marker on Windows sidecars.
    if ! (
        cd "$folder" &&
        sidecar="$(<"$archive.sha256")" &&
        expected="$(sha256sum "$archive")" &&
        [[ "$sidecar" == "$expected" || "$sidecar" == "${expected%% *} *$archive" ]]
    ); then
        echo "Release checksum verification failed for $folder/$archive." >&2
        exit 1
    fi
    assets+=("$folder/$archive" "$folder/$archive.sha256")
done

if (( ${#assets[@]} == 0 )); then
    echo "Select at least one platform." >&2
    exit 1
fi

notes="${NOTES:-$body}"
if [[ "$mode" == --publish ]]; then
    gh release create "$tag" "${assets[@]}" --target "${GITHUB_SHA:?missing release commit}" --title "$tag" --notes "$notes"
else
    printf '%s\n' "$notes"
fi
