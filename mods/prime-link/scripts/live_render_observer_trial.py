#!/usr/bin/env python3
"""Guarded JP24 TrackDeck call-count trial; start restarts Engine once."""

import argparse
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
LAUNCHER = "/usr/Engine/Scripts/engine"
LINK = "/data/prime-unlimited/bin/engine-hooked.sh"
ENGINE = "/usr/Engine/Engine"
TRIAL = "/data/prime-unlimited/prime-link-render-trial"
MARKER = "/tmp/prime-link-render-trial-once"
SHM = "/prime-link-deck-trial"
TIMER = "prime-link-render-restore"
LAUNCHER_SHA = "f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d"
ENGINE_SHA = "63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed"
PRELOAD = "LD_PRELOAD=/data/prime-unlimited/lib/libprime-ui-hook.so"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def transformed(original):
    text = original.decode("utf-8")
    lines = text.splitlines(keepends=True)
    matches = [i for i, line in enumerate(lines) if PRELOAD in line and ENGINE in line]
    if len(matches) != 1 or "prime-link-render-trial" in text:
        raise RuntimeError("launcher differs from the reviewed original")
    index = matches[0]
    line = lines[index]
    indent = line[:len(line) - len(line.lstrip())]
    observed = line.replace(
        PRELOAD, "PRIME_LINK_DECK_SHM=" + SHM + " LD_PRELOAD=" + TRIAL +
        "/libprime-link-deck-observer.so:/data/prime-unlimited/lib/libprime-ui-hook.so"
    )
    lines[index] = (indent + "if test -e " + MARKER + "; then\n" +
                    indent + "    rm -f " + MARKER + "\n" + observed +
                    indent + "else\n" + line + indent + "fi\n")
    return "".join(lines).encode()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("check", "start", "status", "stop"))
    parser.add_argument("--device", required=True)
    parser.add_argument("--ssh-port", type=int, default=2222)
    args = parser.parse_args()
    ssh_base = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6",
                "-p", str(args.ssh_port), "root@" + args.device]

    def ssh(command, data=None, timeout=20):
        result = subprocess.run(ssh_base + [command], input=data,
                                capture_output=True, timeout=timeout)
        if result.returncode:
            raise RuntimeError("JP24 command failed: " +
                               result.stderr.decode(errors="replace")[-500:])
        return result.stdout

    if args.action in ("check", "start"):
        original = ssh("cat " + LAUNCHER)
        if sha(original) != LAUNCHER_SHA:
            raise RuntimeError("Engine launcher SHA-256 changed")
        if ssh("sha256sum " + ENGINE).decode().split()[0] != ENGINE_SHA:
            raise RuntimeError("Engine ELF SHA-256 changed")
        modified = transformed(original)
        ssh("sh -n", modified)
        inodes = ssh("stat -c '%i' " + LAUNCHER + " " + LINK).decode().split()
        if len(inodes) != 2 or inodes[0] != inodes[1]:
            raise RuntimeError("Engine launcher hard link changed")
        if ssh("test -e " + TRIAL + " && echo exists || true").strip():
            raise RuntimeError("render trial already exists")
        if ssh("test -e /dev/shm/" + SHM[1:] + " && echo exists || true").strip():
            raise RuntimeError("render observer ring already exists")
        if ssh("systemctl is-active engine.service").strip() != b"active":
            raise RuntimeError("Engine is not active")
        if args.action == "check":
            print("preflight ok: Engine and launcher hashes, hard link, service, trial path")
            print("reviewed modified launcher SHA-256:", sha(modified))
            return

        with tempfile.TemporaryDirectory(prefix="prime-link-render-build-") as temporary:
            output = Path(temporary)
            env = dict(os.environ, ZIG_LOCAL_CACHE_DIR=str(output / "zig-cache"),
                       ZIG_GLOBAL_CACHE_DIR=str(output / "zig-cache"))
            source = ROOT / "src/audio"
            recipes = (
                ("libprime-link-deck-observer.so", "deck_render_observer.c",
                 ["-shared", "-fPIC", "-ldl", "-lrt"]),
                ("deck-render-observer-meter", "deck_render_observer_meter.c", ["-lrt"]),
            )
            for name, code, options in recipes:
                subprocess.run(["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                                "-Wall", "-Wextra", "-Werror", "-o", str(output / name),
                                str(source / code)] + options,
                               check=True, env=env, timeout=90)
            restore = ("#!/bin/sh\nset -eu\n"
                       "test \"$(sha256sum " + TRIAL + "/original | cut -d' ' -f1)\" = " + LAUNCHER_SHA + "\n"
                       "rm -f " + MARKER + "\n"
                       "cat " + TRIAL + "/original > " + LAUNCHER + "\n"
                       "systemctl restart engine.service\n"
                       "rm -f /dev/shm/" + SHM[1:] + "\n"
                       "rm -rf " + TRIAL + "\n").encode()
            staged = timer_armed = modified_written = False
            try:
                ssh("umask 077; mkdir -m 700 " + TRIAL)
                staged = True
                for name, data in (("original", original), ("modified", modified),
                                   ("restore.sh", restore)) + tuple(
                                       (name, (output / name).read_bytes()) for name, _, _ in recipes):
                    ssh("cat > " + TRIAL + "/" + name + "; chmod 700 " + TRIAL + "/" + name, data)
                hashes = ssh("sha256sum " + TRIAL + "/original " + TRIAL + "/modified").decode()
                if LAUNCHER_SHA not in hashes or sha(modified) not in hashes:
                    raise RuntimeError("staged launcher hash mismatch")
                ssh("systemd-run --quiet --on-active=180s --unit=" + TIMER +
                    " /bin/sh " + TRIAL + "/restore.sh")
                timer_armed = True
                modified_written = True
                ssh("touch " + MARKER + "; cat " + TRIAL + "/modified > " + LAUNCHER +
                    "; test \"$(sha256sum " + LAUNCHER + " | cut -d' ' -f1)\" = " +
                    sha(modified) + "; systemctl restart engine.service", timeout=45)
                for _ in range(30):
                    if ssh("test -e /dev/shm/" + SHM[1:] + " && echo ready || true").strip() == b"ready":
                        print("observer active; automatic restore in 180 seconds")
                        return
                    time.sleep(.5)
                raise RuntimeError("observer record did not appear")
            except Exception:
                if staged:
                    try:
                        if modified_written:
                            ssh("/bin/sh " + TRIAL + "/restore.sh", timeout=45)
                        else:
                            if timer_armed:
                                ssh("systemctl stop " + TIMER + ".timer 2>/dev/null || true")
                            ssh("rm -rf " + TRIAL)
                    except Exception:
                        print("automatic restore timer remains armed; inspect JP24")
                raise
    elif args.action == "status":
        print(ssh(TRIAL + "/deck-render-observer-meter /dev/shm/" + SHM[1:]).decode().strip())
    else:
        ssh("/bin/sh " + TRIAL + "/restore.sh", timeout=45)
        ssh("systemctl stop " + TIMER + ".timer 2>/dev/null || true")
        print("original launcher and Engine restored; trial files removed")


if __name__ == "__main__":
    main()
