#!/usr/bin/env bash
# Build the Go server for every platform we ship.   bash tools/build-go.sh [version]
# Output: giv-linux-amd64, giv-linux-arm64 (what install.sh picks up) and giv-windows-amd64.exe in the repo root.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
VERSION="${1:-$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' package.json | head -n1)}"
LDFLAGS="-s -w -X giv/internal/server.Version=$VERSION -X giv/internal/hub.Version=$VERSION"
for t in linux/amd64 linux/arm64 windows/amd64; do
  os="${t%/*}"; arch="${t#*/}"; out="giv-$os-$arch"; [[ $os == windows ]] && out="$out.exe"
  echo "==> $out ($VERSION)"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/giv
done
