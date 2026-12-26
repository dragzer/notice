#!/usr/bin/env bash
# Run the notice plugin inside a complete dragz stack:
#   1. clone (or reuse) the dragzer/system host repository
#   2. assemble this plugin repository into the host
#   3. start the host's local compose stack
#
# Usage:
#   bash deploy/run.sh [up.sh args...]
#
# Environment:
#   DRAGZ_HOST_DIR     host checkout directory (default: <plugin repo>/.dragz-host)
#   DRAGZ_SYSTEM_REPO  host git URL (default: https://github.com/dragzer/system.git)
#   DRAGZ_SYSTEM_REF   host git ref to clone (default: main)
set -Eeuo pipefail

PLUGIN_ID="notice"
PLUGIN_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST_DIR="${DRAGZ_HOST_DIR:-$PLUGIN_ROOT/.dragz-host}"
SYSTEM_REPO="${DRAGZ_SYSTEM_REPO:-https://github.com/dragzer/system.git}"
SYSTEM_REF="${DRAGZ_SYSTEM_REF:-main}"

if [ ! -d "$HOST_DIR/.git" ]; then
  echo "==> cloning dragzer/system host into $HOST_DIR"
  mkdir -p "$(dirname "$HOST_DIR")"
  git clone --depth 1 --branch "$SYSTEM_REF" "$SYSTEM_REPO" "$HOST_DIR"
else
  echo "==> reusing host checkout at $HOST_DIR"
fi

echo "==> packing $PLUGIN_ID plugin source"
archive="$(mktemp)"
trap 'rm -f "$archive"' EXIT
git -C "$PLUGIN_ROOT" archive --format=zip --prefix=plugin/ -o "$archive" HEAD

echo "==> assembling $PLUGIN_ID into host"
(
  cd "$HOST_DIR/backend"
  go run ./cmd/assemble-plugin -zip "$archive" -force
  cp "$PLUGIN_ROOT"/backend/*_test.go "plugins/$PLUGIN_ID/" 2>/dev/null || true
)

echo "==> starting host stack"
cd "$HOST_DIR"
exec bash deploy/scripts/up.sh "$@"
