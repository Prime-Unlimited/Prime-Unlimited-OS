#!/bin/sh
set -eu
SOURCE=${1:-/usr/Engine/Scripts/engine}
TARGET=${2:-/data/prime-unlimited/bin/engine-hooked.sh}
RUNTIME=${3:-/data/prime-unlimited/lib/libprime-runtime.so.1}
UI_HOOK=${4:-/data/prime-unlimited/lib/libprime-ui-hook.so}
[ -s "$SOURCE" ] || { echo "missing firmware launcher: $SOURCE" >&2; exit 1; }
HITS=$(grep -c '^[[:space:]]*/usr/Engine/Engine -d0\([[:space:]]\|$\)' "$SOURCE" || true)
[ "$HITS" = 1 ] || {
    echo "unsupported firmware launcher: expected one Engine invocation, found $HITS" >&2
    exit 1
}

PRELOAD=$UI_HOOK
[ ! -s "$RUNTIME" ] || PRELOAD=$RUNTIME:$PRELOAD
DIR=$(dirname "$TARGET")
mkdir -p "$DIR"
TMP=$(mktemp "$DIR/.engine-hooked.XXXXXX")
trap 'rm -f "$TMP"' EXIT HUP INT TERM
sed "s#^[[:space:]]*/usr/Engine/Engine -d0#\tQML_DISABLE_DISK_CACHE=1 LD_PRELOAD=$PRELOAD /usr/Engine/Engine -d0#" \
    "$SOURCE" > "$TMP"
chmod 755 "$TMP"
grep -Fq "LD_PRELOAD=$PRELOAD /usr/Engine/Engine -d0" "$TMP"
mv "$TMP" "$TARGET"
trap - EXIT HUP INT TERM
