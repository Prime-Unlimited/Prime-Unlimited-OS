#!/bin/sh
set -eu
ROOT=/data/prime-unlimited
if [ -x "$ROOT/bin/detect-engine-version.sh" ]; then
    FIRMWARE=$("$ROOT/bin/detect-engine-version.sh")
else
    VERSION_FILE=/tmp/com.denondj.engine.version
    WAIT=30
    while [ ! -s "$VERSION_FILE" ] && [ "$WAIT" -gt 0 ]; do sleep 1; WAIT=$((WAIT - 1)); done
    FIRMWARE=$(sed -n 's/^[[:space:]]*"Version"[[:space:]]*:[[:space:]]*"\([0-9][0-9.]*\)"[[:space:]]*,\{0,1\}[[:space:]]*$/\1/p' "$VERSION_FILE")
    [ -n "$FIRMWARE" ] || FIRMWARE=$(tr -d '\r\n' < "$VERSION_FILE")
    printf '%s\n' "$FIRMWARE" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || {
        echo "invalid or unavailable Engine version" >&2
        exit 1
    }
fi
exec "$ROOT/bin/prime-unlimited-runtime-api" \
	-media-import-live \
	-media-import-writes \
    -listen 127.0.0.1:8098 \
    -model JC11S \
    -firmware "$FIRMWARE" \
    -architecture armv7l \
    -abi gnueabihf \
    -root "$ROOT" \
    -catalog "$ROOT/catalog/catalog.json" \
    -catalog-signature "$ROOT/catalog/catalog.sig.json" \
    -catalog-trust-key "$ROOT/trust/catalog-key.json" \
    -catalog-url "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/refs/heads/feat/prime-unlimited-mod-loader/modloader/catalog/jc11s.json" \
    -catalog-signature-url "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/refs/heads/feat/prime-unlimited-mod-loader/modloader/catalog/jc11s.sig.json" \
    -auth-token "$ROOT/auth/mutation.token" \
    -cache-root "$ROOT/cache/packages" \
    -staging-root "$ROOT/staging/packages"
