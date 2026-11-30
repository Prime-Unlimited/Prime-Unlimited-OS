#!/bin/sh
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
export TMPDIR=${TMPDIR:-/home/pi/.cache/go-tmp}
export GOTMPDIR="$TMPDIR"
export GOCACHE=${GOCACHE:-/home/pi/.cache/go-build}
mkdir -p "$TMPDIR" "$GOCACHE" "$HERE/build/jc11s" "$HERE/build/jp24"
GO=/home/pi/.local/go/bin/go
( cd "$HERE" && "$GO" test -count=1 -timeout 120s . )
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 "$GO" build -C "$HERE" -trimpath -ldflags='-s -w -buildid=' -o "$HERE/build/jc11s/prime-runtime-broker" .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -C "$HERE" -trimpath -ldflags='-s -w -buildid=' -o "$HERE/build/jp24/prime-runtime-broker" .
file "$HERE/build/jc11s/prime-runtime-broker" "$HERE/build/jp24/prime-runtime-broker"
