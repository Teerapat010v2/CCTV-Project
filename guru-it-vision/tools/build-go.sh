#!/usr/bin/env bash
# Build the Go server for every platform we ship.   bash tools/build-go.sh [version]
# Output: giv-linux-amd64, giv-linux-arm64 (what install.sh picks up), giv-windows-amd64.exe and the Windows desktop
# window guruview-windows-amd64.exe (own module in app-windows/) in the repo root.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
VERSION="${1:-$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' package.json | head -n1)}"
# The update source is built in, so customers never type it: by default the latest GitHub release of this repository.
# GIV_UPDATE_URL=https://your-hub/updates uses your own server instead.
UPDATE_URL="${GIV_UPDATE_URL:-https://github.com/Teerapat010v2/CCTV-Project/releases/latest/download}"
LDFLAGS="-s -w -X giv/internal/server.Version=$VERSION -X giv/internal/hub.Version=$VERSION -X giv/internal/hub.DefaultUpdateURL=$UPDATE_URL"
for t in linux/amd64 linux/arm64 windows/amd64; do
  os="${t%/*}"; arch="${t#*/}"; out="giv-$os-$arch"; [[ $os == windows ]] && out="$out.exe"
  echo "==> $out ($VERSION)"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/giv
done
echo "==> guruview-windows-amd64.exe (desktop window)"
(cd app-windows && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o ../guruview-windows-amd64.exe .)
