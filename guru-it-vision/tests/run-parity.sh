#!/usr/bin/env bash
# Starts the Node server and the Go server on scratch data, runs tests/parity.js against both and diffs the result.
#   bash tests/run-parity.sh            (needs: node, go)
# Known, intended differences (Go is better): static-badpct (Go's HTTP layer answers a bad %-escape itself),
# export-nothing (Go says "FFmpeg not installed", Node a generic 500), big-body (Go answers 413, Node drops the socket).
# hub-bearer-me/users/devices (the hub token may only read status in Go: health, cameras, storage; Node still lets it do everything).
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
T="$(mktemp -d)"; trap 'kill $NP $GP 2>/dev/null; rm -rf "$T"' EXIT
go build -o "$T/giv" ./cmd/giv || exit 1
for k in node go; do mkdir -p "$T/$k"; printf '%s' 'Admin-pass-1' | { [[ $k == node ]] && GIV_DATA_DIR="$T/$k" node server/cli.js set-user admin admin || GIV_DATA_DIR="$T/$k" "$T/giv" set-user admin admin; } >/dev/null; done
GIV_DATA_DIR="$T/node" GIV_PORT=18099 GIV_LISTEN=127.0.0.1 node server/app.js >/dev/null 2>&1 & NP=$!
GIV_DATA_DIR="$T/go" GIV_PORT=18098 GIV_LISTEN=127.0.0.1 "$T/giv" >/dev/null 2>&1 & GP=$!
sleep 3
mask() { sed -E 's/code="[A-Z0-9-]{9}"/code="X"/; s/id="[a-f0-9]{8}"/id="X"/'; }
node tests/parity.js http://127.0.0.1:18099 admin 'Admin-pass-1' | mask > "$T/node.txt"
node tests/parity.js http://127.0.0.1:18098 admin 'Admin-pass-1' | mask > "$T/go.txt"
if diff "$T/node.txt" "$T/go.txt"; then echo "IDENTICAL"; else echo "(differences above)"; fi
