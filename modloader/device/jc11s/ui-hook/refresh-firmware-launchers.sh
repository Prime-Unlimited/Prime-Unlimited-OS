#!/bin/sh
# Rebuild persistent wrappers from the launcher shipped by the current OFW.
set -eu
PU=${PU_ROOT:-/data/prime-unlimited}
ENGINE=${ENGINE_LAUNCHER:-/usr/Engine/Scripts/engine}
RUNENGINE=${RUNENGINE_LAUNCHER:-/usr/Engine/Scripts/runengine}
GENERATOR=${WRAPPER_GENERATOR:-$PU/bin/make-engine-wrapper.sh}
MOUNTS=${MOUNTS_FILE:-/proc/mounts}

mounted() {
    awk -v target="$1" '$2 == target { found=1 } END { exit !found }' "$MOUNTS"
}

# Never learn from our own bind mount: that would turn the wrapper into its
# own firmware source and can cause recursion on the next boot.
if mounted "$ENGINE" || mounted "$RUNENGINE"; then
    echo "firmware launcher refresh skipped: launcher already bind-mounted" >&2
    exit 0
fi
[ -x "$GENERATOR" ] || { echo "wrapper generator missing: $GENERATOR" >&2; exit 1; }
[ -s "$ENGINE" ] && [ -s "$RUNENGINE" ] || { echo "firmware launchers missing" >&2; exit 1; }

mkdir -p "$PU/bin"
RUN_TMP=$(mktemp "$PU/bin/.runengine.real.XXXXXX")
trap 'rm -f "$RUN_TMP"' EXIT HUP INT TERM
cp "$RUNENGINE" "$RUN_TMP"
chmod 755 "$RUN_TMP"
mv "$RUN_TMP" "$PU/bin/runengine.real"
trap - EXIT HUP INT TERM

"$GENERATOR" "$ENGINE" "$PU/bin/engine-hooked.sh" \
    "$PU/lib/libprime-runtime.so.1" "$PU/lib/libprime-ui-hook.so"
echo "firmware launchers refreshed"
