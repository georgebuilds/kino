#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
# Wails type-checks the embedded assets path even without a frontend build.
mkdir -p frontend/dist
if [[ ! -f frontend/dist/index.html ]]; then
    touch frontend/dist/index.html
fi
# The services are platform independent. The server tag avoids linking a
# platform WebView while the generator loads the Go package.
CGO_ENABLED=0 wails3 generate bindings -f '-tags server' -ts -d frontend/bindings .
