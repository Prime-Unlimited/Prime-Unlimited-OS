#!/bin/sh
set -eu
ROOT=${PU_ROOT:-/data/prime-unlimited}
DETECTOR=${ENGINE_VERSION_DETECTOR:-$ROOT/bin/detect-engine-version.sh}
if [ -x "$DETECTOR" ]; then
    FIRMWARE=$($DETECTOR)
else
    # r24 is the allowlist bridge from r23. It cannot carry the new detector
    # yet, so it remains exact to the currently verified JP24 firmware.
    FIRMWARE=5.3.0
fi
set --
if [ "$FIRMWARE" = 5.4.0 ]; then
    set -- -media-import-live -media-import-writes
fi
exec "$ROOT/bin/prime-unlimited-runtime-api" \
    "$@" \
    -listen 127.0.0.1:8098 \
    -model JP24 \
    -firmware "$FIRMWARE" \
    -architecture aarch64 \
    -abi gnu \
    -root "$ROOT" \
    -catalog "$ROOT/catalog/catalog.json" \
    -catalog-signature "$ROOT/catalog/catalog.sig.json" \
    -catalog-trust-key "$ROOT/trust/catalog-key.json" \
    -catalog-url "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/feat/prime-unlimited-mod-loader/modloader/catalog/jp24.json" \
    -catalog-signature-url "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/feat/prime-unlimited-mod-loader/modloader/catalog/jp24.sig.json" \
    -auth-token "$ROOT/auth/mutation.token" \
    -cache-root "$ROOT/cache/packages" \
    -staging-root "$ROOT/staging/packages"
