#!/bin/sh
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT=$(mktemp -d /home/pi/.cache/go-tmp/rt-launch-XXXXXX)
trap 'rm -rf "$ROOT"' EXIT
mkdir -p "$ROOT/os" "$ROOT/logs"
PCM=/data/prime-unlimited/lib/libprime-pcm-live.so
HOOK=/data/prime-unlimited/lib/libprime-ui-hook.so
RT=/data/prime-unlimited/os/slots/b/lib/libprime-runtime.so
LINE="QML_DISABLE_DISK_CACHE=1 LD_PRELOAD=${PCM}:${HOOK} /usr/Engine/Engine -d0"
fail() { printf 'launch-test: %s\n' "$1" >&2; exit 1; }

reset() {
    printf '%s\n' "$LINE" >"$ROOT/launcher"
    printf 'b\n' >"$ROOT/os/current"
    rm -f "$ROOT/os/pending-restart.json" "$ROOT/os/boot-fail" "$ROOT/os/boot-stamp" "$ROOT/os/boot-ok" "$ROOT/logs/runtime-launch.log"
}

run() {
    "$HERE/launch.sh" "$ROOT" "$ROOT/launcher"
}

reset
printf '{"accepted":true,"version":"0.1.1"}\n' >"$ROOT/os/pending-restart.json"
run
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${RT}:${HOOK} "*) ;;
    *) fail "accepted start kept $got" ;;
esac
case "$got" in
    *pcm-live*) fail "accepted start stacked dvs" ;;
esac

reset
printf '{"accepted":true,"version":"0.1.1"}\n' >"$ROOT/os/pending-restart.json"
printf '%s\n' "$LINE" >"$ROOT/launcher"
printf 'QML_DISABLE_DISK_CACHE=1 LD_PRELOAD=%s:%s:%s /usr/Engine/Engine -d0\n' "$PCM" "$RT" "$HOOK" >"$ROOT/launcher"
run
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${RT}:${HOOK} "*) ;;
    *) fail "stacked line stayed $got" ;;
esac
case "$got" in
    *pcm-live*) fail "stack was not removed" ;;
esac

reset
run
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${PCM}:${HOOK} "*) ;;
    *) fail "unaccepted start changed $got" ;;
esac

reset
printf 'QML_DISABLE_DISK_CACHE=1 LD_PRELOAD=%s:%s /usr/Engine/Engine -d0\n' "$RT" "$HOOK" >"$ROOT/launcher"
run
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${PCM}:${HOOK} "*) ;;
    *) fail "runtime stayed without acceptance: $got" ;;
esac

reset
printf 'QML_DISABLE_DISK_CACHE=1 LD_PRELOAD=%s:%s:/tmp/other.so /usr/Engine/Engine -d0\n' "$PCM" "$HOOK" >"$ROOT/launcher"
cp "$ROOT/launcher" "$ROOT/before"
inode=$(stat -c %i "$ROOT/launcher")
if run; then fail "foreign library was accepted"; fi
cmp -s "$ROOT/before" "$ROOT/launcher" || fail "foreign library changed the launcher"
[ "$(stat -c %i "$ROOT/launcher")" = "$inode" ] || fail "foreign library changed the inode"

reset
printf '%s\nLD_PRELOAD=%s:%s\n' "$LINE" "$PCM" "$HOOK" >"$ROOT/launcher"
cp "$ROOT/launcher" "$ROOT/before"
if run; then fail "two preload lines were accepted"; fi
cmp -s "$ROOT/before" "$ROOT/launcher" || fail "two preload lines changed the launcher"

reset
printf '{"accepted":true,"version":"0.1.1"}\n' >"$ROOT/os/pending-restart.json"
printf '2\n' >"$ROOT/os/boot-fail"
now=$(date +%s)
touch -d "@$((now - 10))" "$ROOT/os/boot-stamp"
inode=$(stat -c %i "$ROOT/launcher")
run
[ "$(awk 'NR==1{print;exit}' "$ROOT/os/boot-fail")" = "3" ] || fail "boot-fail did not reach 3"
grep -q '"accepted":false' "$ROOT/os/pending-restart.json" || fail "acceptance stayed after three failures"
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${PCM}:${HOOK} "*) ;;
    *) fail "failed start left $got" ;;
esac
[ "$(stat -c %i "$ROOT/launcher")" = "$inode" ] || fail "rewrite changed the inode"

reset
printf '{"accepted":true,"version":"0.1.1"}\n' >"$ROOT/os/pending-restart.json"
printf '0\n' >"$ROOT/os/boot-fail"
now=$(date +%s)
touch -d "@$((now - 10))" "$ROOT/os/boot-stamp"
touch -d "@$((now - 5))" "$ROOT/os/boot-ok"
run
[ "$(awk 'NR==1{print;exit}' "$ROOT/os/boot-fail")" = "0" ] || fail "fresh boot-ok counted as a failure"
got=$(awk '/LD_PRELOAD=/{print}' "$ROOT/launcher")
case "$got" in
    *"LD_PRELOAD=${RT}:${HOOK} "*) ;;
    *) fail "healthy accepted start left $got" ;;
esac

printf 'launch-test: ok\n'
