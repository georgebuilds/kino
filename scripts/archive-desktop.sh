#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
version="${1:?usage: bash scripts/archive-desktop.sh VERSION}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
mkdir -p release
base="kino-v$version-$(go env GOOS)-$(go env GOARCH)"

case "$(go env GOOS)" in
    linux)
        archive="$base.tar.gz"
        tar -C build/bin -czf "release/$archive" kino
        ;;
    darwin)
        archive="$base.zip"
        ditto -c -k --keepParent --sequesterRsrc build/bin/kino.app "release/$archive"
        ;;
    windows)
        archive="$base.zip"
        # Use a new ZIP so removed entries cannot survive repeated local runs.
        rm -f "release/$archive"
        (cd build/bin && 7z a "../../release/$archive" kino.exe)
        ;;
    *)
        echo "Unsupported package target." >&2
        exit 1
        ;;
esac

cd release
if command -v sha256sum >/dev/null; then
    checksum=(sha256sum)
else
    checksum=(shasum -a 256)
fi
"${checksum[@]}" "$archive" > "$archive.sha256"
"${checksum[@]}" -c "$archive.sha256"
