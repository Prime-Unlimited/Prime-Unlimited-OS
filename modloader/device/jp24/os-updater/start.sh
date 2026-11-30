#!/bin/sh
set -eu
ROOT=/data/prime-unlimited
exec "$ROOT/bin/prime-os-updater" \
  -listen 127.0.0.1:8100 -root "$ROOT" \
  -model JP24 -arch aarch64 -abi gnu -firmware 5.3.0
