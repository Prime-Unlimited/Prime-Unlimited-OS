#!/bin/sh
# Compatibility entry for the r24-r30 global bundle allowlist. JP24 launcher
# refresh is managed by activate-jp24.sh; JC11S scripts must never run here.
echo 'JC11S launcher helper is unavailable on JP24' >&2
exit 1
