#!/bin/sh
set -eu
ROOT=${PU_ROOT:-/data/prime-unlimited}
DETECTOR=${ENGINE_VERSION_DETECTOR:-$ROOT/bin/detect-engine-version.sh}
if [ -x "$DETECTOR" ]; then
  FIRMWARE=$($DETECTOR)
else
  # r24 bridge fallback; r25 installs the detector before any firmware update.
  FIRMWARE=5.3.0
fi
exec "$ROOT/bin/prime-os-updater" \
  -listen 127.0.0.1:8100 -root "$ROOT" \
  -model JP24 -arch aarch64 -abi gnu -firmware "$FIRMWARE"
