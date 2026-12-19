#!/usr/bin/env bash
# Builds dist/guru-it-vision-linux-amd64.tar.gz: the folder you copy to a Linux server and install with
# sudo bash guru-it-vision/install.sh        bash tools/package-linux.sh [version]
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
VERSION="${1:-$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' package.json | head -n1)}"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
P="$T/guru-it-vision"; mkdir -p "$P/ai" dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X giv/internal/server.Version=$VERSION -X giv/internal/hub.Version=$VERSION" -o "$P/giv-linux-amd64" ./cmd/giv
cp install.sh enable-https.sh prepare-disk.sh uninstall.sh README.md update-public.pem LICENSE THIRD_PARTY_NOTICES.md "$P/"
cp ai/helper.js "$P/ai/"
tar -czf dist/guru-it-vision-linux-amd64.tar.gz -C "$T" guru-it-vision
echo "dist/guru-it-vision-linux-amd64.tar.gz  ($VERSION)  sha256 $(sha256sum dist/guru-it-vision-linux-amd64.tar.gz | cut -d' ' -f1)"
tar -tzf dist/guru-it-vision-linux-amd64.tar.gz | sed 's/^/  /'
