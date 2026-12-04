#!/bin/sh
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
python3 "$HERE/embed.py"
mkdir -p "$HERE/../bin"
arm-linux-gnueabihf-gcc -Os -s -std=c11 -Wall -Wextra -Werror "$HERE/main.c" -o "$HERE/../bin/remote-touch-fx-armhf"
aarch64-linux-gnu-gcc -Os -s -std=c11 -Wall -Wextra -Werror "$HERE/main.c" -o "$HERE/../bin/remote-touch-fx-aarch64"
