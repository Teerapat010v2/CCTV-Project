#!/usr/bin/env bash
# Ship an update in one command: build, sign, and (optionally) upload to the central server.
#   bash tools/publish.sh 0.2.0 "what changed"
# then attach everything in dist/release/ to a new GitHub release tagged v0.2.0 (not a pre-release): installed copies
# read the latest release. Own server instead: GIV_UPDATE_URL=https://hub/updates PUBLISH_TO=user@host:/path/releases/
# Needs release-keys/update-private.pem (not in git: keep a backup, or installed copies refuse the update).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
VERSION="${1:?usage: publish.sh <version> [notes]}"; NOTES="${2:-}"
bash tools/build-go.sh "$VERSION"
go run ./cmd/giv-release "$VERSION" "$NOTES"
if [[ -n "${PUBLISH_TO:-}" ]]; then
  scp dist/release/* "$PUBLISH_TO"
  echo "Uploaded to $PUBLISH_TO"
else
  echo "Attach every file in dist/release/ to a new release, then publish it:"
  echo "  https://github.com/Teerapat010v2/CCTV-Project/releases/new?tag=v$VERSION"
fi
