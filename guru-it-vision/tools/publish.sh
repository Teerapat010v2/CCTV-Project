#!/usr/bin/env bash
# Ship an update in one command: build, sign, and (optionally) upload to the central server.
#   GIV_UPDATE_URL=https://hub.example.com/updates PUBLISH_TO=user@host:/path/to/releases/ bash tools/publish.sh 0.2.0 "what changed"
# Without PUBLISH_TO the signed files stay in dist/release/ for you to upload to the hub's releases folder.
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
  echo "Upload everything in dist/release/ to the hub's releases folder."
fi
