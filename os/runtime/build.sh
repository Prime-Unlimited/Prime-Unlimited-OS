#!/bin/sh
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
export TMPDIR=${TMPDIR:-/home/pi/.cache/go-tmp}
mkdir -p "$TMPDIR" "$HERE/build/host" "$HERE/build/jc11s" "$HERE/build/jp24"
FLAGS="-shared -fPIC -O2 -fno-exceptions -fno-asynchronous-unwind-tables -fno-unwind-tables"
build_one() {
    CC=$1
    OUT=$2
    "$CC" $FLAGS -o "$OUT/libprime-runtime.so.1" "$HERE/runtime.c" -ldl -lpthread -lrt
}
build_one gcc "$HERE/build/host"
cp "$HERE/build/host/libprime-runtime.so.1" "$HERE/build/jp24/libprime-runtime.so.1"
build_one arm-linux-gnueabihf-gcc "$HERE/build/jc11s"
gcc -shared -fPIC -O2 -o "$HERE/build/host/libfake-pcm.so" "$HERE/fake_pcm.c"
gcc -O2 -o "$HERE/build/host/prime-rt-test" "$HERE/rt_test.c" "$HERE/build/host/libfake-pcm.so" -ldl
SOCK="$HERE/build/host/runtime.sock"
rm -f "$SOCK" /dev/shm/prime-runtime-capture
export PRIME_RT_TEST=1
export PRIME_RT_PROFILE=JC11S
export PRIME_RT_SOCK="$SOCK"
export PRIME_RT_SHM=/dev/shm/prime-runtime-capture
export PRIME_RT_LOG="$HERE/build/host/runtime.log"
export PRIME_RT_BOOT_OK="$HERE/build/host/boot-ok"
rm -f "$PRIME_RT_BOOT_OK"
export LD_PRELOAD="$HERE/build/host/libprime-runtime.so.1:$HERE/build/host/libfake-pcm.so"
"$HERE/build/host/prime-rt-test"
unset LD_PRELOAD
echo "runtime tests passed"
