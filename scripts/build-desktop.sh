#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
version="${1:?usage: bash scripts/build-desktop.sh VERSION}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]

feedback_url="${KINO_FEEDBACK_URL:-}"
if [[ "$feedback_url" =~ [[:space:][:cntrl:]] ]]; then
    echo "KINO_FEEDBACK_URL must be a single URL." >&2
    exit 1
fi
export GOTOOLCHAIN=local
export CGO_ENABLED=1
ldflags="-s -w -X main.version=$version -X main.feedbackEndpoint=$feedback_url"
mkdir -p build/bin

case "$(go env GOOS)" in
    linux)
        go build -trimpath -tags production,gtk3 -ldflags "$ldflags" -o build/bin/kino .
        ;;
    darwin)
        # Go 1.27 is supported in the build trial with its own explicit minimum.
        mac_min="${KINO_MACOS_MIN_VERSION:-12.0}"
        export MACOSX_DEPLOYMENT_TARGET="$mac_min"
        export CGO_CFLAGS="-mmacosx-version-min=$mac_min"
        export CGO_LDFLAGS="-mmacosx-version-min=$mac_min"
        app=build/bin/kino.app
        mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
        go build -trimpath -tags production -ldflags "$ldflags" -o "$app/Contents/MacOS/kino" .
        sed -e "s/@VERSION@/$version/g" -e "s/@MACOS_MIN@/$mac_min/g" \
            build/darwin/Info.plist.in > "$app/Contents/Info.plist"
        wails3 generate icons -input build/appicon.png \
            -macfilename "$app/Contents/Resources/iconfile.icns" -windowsfilename build/bin/icon.ico
        plutil -lint "$app/Contents/Info.plist"
        xcrun vtool -show-build "$app/Contents/MacOS/kino" | awk -v want="$mac_min" '
            $1 == "minos" && $2 == want { found = 1 }
            END { exit !found }
        '
        codesign --force --sign - "$app"
        codesign --verify --deep --strict --verbose=2 "$app"
        ;;
    windows)
        arch="$(go env GOARCH)"
        resource="kino_windows_$arch.syso"
        trap 'rm -f "$resource"' EXIT
        sed "s/@VERSION@/$version/g" build/windows/info.json.in > build/bin/info.json
        sed "s/@VERSION@/$version/g" build/windows/wails.exe.manifest.in > build/bin/kino.exe.manifest
        wails3 generate syso -arch "$arch" -icon build/windows/icon.ico \
            -manifest build/bin/kino.exe.manifest -info build/bin/info.json -out "$resource"
        CGO_ENABLED=0 go build -trimpath -tags production -ldflags "$ldflags -H windowsgui" -o build/bin/kino.exe .
        ;;
    *)
        echo "Run the build on Linux, macOS, or Windows." >&2
        exit 1
        ;;
esac
