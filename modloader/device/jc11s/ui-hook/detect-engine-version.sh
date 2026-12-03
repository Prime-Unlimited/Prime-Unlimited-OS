#!/bin/sh
# Print the installed Engine OS semantic version without guessing a fallback.
set -eu
VERSION_FILE=${ENGINE_VERSION_FILE:-/tmp/com.denondj.engine.version}
WAIT_SECONDS=${ENGINE_VERSION_WAIT_SECONDS:-30}

while [ ! -s "$VERSION_FILE" ] && [ "$WAIT_SECONDS" -gt 0 ]; do
    sleep 1
    WAIT_SECONDS=$((WAIT_SECONDS - 1))
done
[ -s "$VERSION_FILE" ] || { echo "Engine version file unavailable: $VERSION_FILE" >&2; exit 1; }

VERSION=$(sed -n 's/^[[:space:]]*"Version"[[:space:]]*:[[:space:]]*"\([0-9][0-9.]*\)"[[:space:]]*,\{0,1\}[[:space:]]*$/\1/p' "$VERSION_FILE")
# Early development fixtures used a single plain SemVer line.
[ -n "$VERSION" ] || VERSION=$(tr -d '\r\n' < "$VERSION_FILE")
case "$VERSION" in
    ''|*[!0-9.]*) echo "invalid Engine version: $VERSION" >&2; exit 1 ;;
esac
printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || {
    echo "invalid Engine version: $VERSION" >&2
    exit 1
}
printf '%s\n' "$VERSION"
