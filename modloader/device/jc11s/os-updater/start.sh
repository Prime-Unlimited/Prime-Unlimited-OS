#!/bin/sh
set -eu

ROOT=${PU_ROOT:-/data/prime-unlimited}
DETECTOR=${ENGINE_VERSION_DETECTOR:-$ROOT/bin/detect-engine-version.sh}

[ -x "$DETECTOR" ] || {
    echo "Engine version detector unavailable: $DETECTOR" >&2
    exit 1
}
FIRMWARE=$($DETECTOR)

exec "$ROOT/bin/prime-os-updater" \
    -root "$ROOT" \
    -listen 127.0.0.1:8100 \
    -model JC11S \
    -arch armv7l \
    -abi gnueabihf \
    -firmware "$FIRMWARE"
