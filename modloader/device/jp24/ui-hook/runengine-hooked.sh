#!/bin/sh
# Prime Unlimited wrapper that injects the central runtime before the UI hook.
export LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so
exec /data/prime-unlimited/bin/runengine.real "$@"
