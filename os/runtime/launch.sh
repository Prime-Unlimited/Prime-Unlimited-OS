#!/bin/sh
# Decide the one LD_PRELOAD line before Engine starts.
# Usage: launch.sh ROOT LAUNCHER
# ROOT holds os/current, os/pending-restart.json, os/boot-fail, os/boot-stamp, os/boot-ok.
# The launcher file is rewritten in place. A symlink is left untouched.
set -eu

if [ "$#" -ne 2 ]; then
    echo "usage: launch.sh ROOT LAUNCHER" >&2
    exit 2
fi

ROOT=$1
LAUNCHER=$2
PCM=/data/prime-unlimited/lib/libprime-pcm-live.so
HOOK=/data/prime-unlimited/lib/libprime-ui-hook.so
OS=$ROOT/os
LOG=$ROOT/logs/runtime-launch.log

note() {
    mkdir -p "$ROOT/logs"
    printf '%s\n' "$1" >>"$LOG"
}

if [ -L "$LAUNCHER" ] || [ ! -f "$LAUNCHER" ] || [ ! -d "$ROOT" ]; then
    note "launcher preload left unchanged"
    exit 1
fi

SLOT=
if [ -f "$OS/current" ]; then
    SLOT=$(awk 'NR==1 { gsub(/[^a-z]/, ""); print; exit }' "$OS/current")
fi
case "$SLOT" in
    a|b) RUNTIME=/data/prime-unlimited/os/slots/$SLOT/lib/libprime-runtime.so ;;
    *) SLOT=; RUNTIME= ;;
esac

ACCEPTED=0
VERSION=
if [ -f "$OS/pending-restart.json" ]; then
    PENDING=$(awk 'NR==1 { sub(/\r/, ""); print; exit }' "$OS/pending-restart.json")
    case "$PENDING" in
        '{"accepted":true,"version":"'[0-9]*'.'[0-9]*'.'[0-9]*'"}')
            ACCEPTED=1
            VERSION=${PENDING#*'{"accepted":true,"version":"'}
            VERSION=${VERSION%'"}'}
            ;;
        *)
            ACCEPTED=0
            ;;
    esac
fi

FAIL=0
if [ -f "$OS/boot-fail" ]; then
    FAIL=$(awk 'NR==1 && $0 ~ /^[0-9]+$/ { print; found=1 } END { if (!found) exit 1 }' "$OS/boot-fail") || {
        note "launcher preload left unchanged"
        exit 1
    }
fi

NOW=$(date +%s)
if [ -f "$OS/boot-stamp" ]; then
    OLD=$(stat -c %Y "$OS/boot-stamp")
    AGE=$((NOW - OLD))
    if [ "$AGE" -lt 30 ]; then
        OKTIME=0
        if [ -f "$OS/boot-ok" ]; then
            OKTIME=$(stat -c %Y "$OS/boot-ok")
        fi
        if [ "$OKTIME" -le "$OLD" ] && [ "$FAIL" -lt 3 ]; then
            FAIL=$((FAIL + 1))
        fi
    fi
fi

MODE=off
if [ "$ACCEPTED" -eq 1 ] && [ "$FAIL" -lt 3 ] && [ -n "$RUNTIME" ]; then
    MODE=on
fi

INODE=$(stat -c %i "$LAUNCHER")
if ! NEXT=$(awk -v mode="$MODE" -v runtime="$RUNTIME" -v pcm="$PCM" -v hook="$HOOK" '
function refuse() { exit 2 }
function allowed(part) {
    return part == pcm || part == hook || part == "/data/prime-unlimited/os/slots/a/lib/libprime-runtime.so" || part == "/data/prime-unlimited/os/slots/b/lib/libprime-runtime.so"
}
NR == 1 { text = $0 }
NR > 1 { text = text "\n" $0 }
END {
    if (index(text, "LD_PRELOAD=") == 0) refuse()
    hits = split(text, lines, "\n")
    count = 0
    for (i = 1; i <= hits; i++) if (index(lines[i], "LD_PRELOAD=") > 0) { count++; at = i }
    if (count != 1) refuse()
    line = lines[at]
    if (gsub(/LD_PRELOAD=/, "&", line) != 1) refuse()
    rest = substr(line, index(line, "LD_PRELOAD=") + 11)
    value = rest
    suffix = ""
    space = match(rest, /[ \t]/)
    if (space > 0) {
        value = substr(rest, 1, space - 1)
        suffix = substr(rest, space)
    }
    if (value == "" || index(value, "..") > 0) refuse()
    n = split(value, parts, ":")
    seen_pcm = 0
    seen_hook = 0
    seen_rt = 0
    for (i = 1; i <= n; i++) {
        if (!allowed(parts[i])) refuse()
        if (parts[i] == pcm) seen_pcm++
        else if (parts[i] == hook) seen_hook++
        else seen_rt++
    }
    if (seen_hook != 1 || seen_pcm > 1 || seen_rt > 1) refuse()
    if (mode == "on") {
        if (runtime == "") refuse()
        next_value = runtime ":" hook
    } else {
        next_value = pcm ":" hook
    }
    prefix = substr(line, 1, index(line, "LD_PRELOAD=") + 10)
    lines[at] = prefix next_value suffix
    out = lines[1]
    for (i = 2; i <= hits; i++) out = out "\n" lines[i]
    if (substr(text, length(text), 1) == "\n" && substr(out, length(out), 1) != "\n") out = out "\n"
    printf "%s", out
}
' "$LAUNCHER"); then
    note "launcher preload left unchanged"
    exit 1
fi

CUR=$(cat "$LAUNCHER"; printf x)
NEW=$(printf '%s' "$NEXT"; printf x)
if [ "$CUR" != "$NEW" ]; then
    printf '%s' "$NEXT" >"$LAUNCHER"
fi

if [ "$(stat -c %i "$LAUNCHER")" != "$INODE" ]; then
    note "launcher inode changed"
    exit 1
fi

mkdir -p "$OS"
printf '%s\n' "$FAIL" >"$OS/boot-fail"
if [ -n "$SLOT" ]; then
    printf '%s\n' "$SLOT" >"$OS/boot-stamp"
else
    printf 'none\n' >"$OS/boot-stamp"
fi
if [ "$FAIL" -ge 3 ] && [ "$ACCEPTED" -eq 1 ]; then
    if [ -n "$VERSION" ]; then
        printf '{"accepted":false,"version":"%s"}\n' "$VERSION" >"$OS/pending-restart.json"
    fi
    note "runtime removed after repeated start failure"
else
    case "$MODE" in
        on) note "runtime prepared for the next engine start" ;;
        *) note "runtime left out of the engine start" ;;
    esac
fi
exit 0
