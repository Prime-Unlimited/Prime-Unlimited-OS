#!/usr/bin/env python3
"""Controlled JP24 automated line-in to output route trial. `check` is read-only; `start` restarts Engine."""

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
TRIAL = "/data/prime-unlimited/prime-link-route-trial"
MARKER = "/tmp/prime-link-route-trial-once"
SHM = "/prime-link-probe-route-trial"
OUTPUT_SHM = "/prime-link-output-route-trial"
TIMER = "prime-link-route-restore"
EXPECTED_LAUNCHER = "f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d"
ORIGINAL_PRELOAD = "LD_PRELOAD=/data/prime-unlimited/lib/libprime-ui-hook.so"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def transformed(original):
    text = original.decode("utf-8")
    lines = text.splitlines(keepends=True)
    matches = [i for i, line in enumerate(lines) if ORIGINAL_PRELOAD in line and "/usr/Engine/Engine" in line]
    if len(matches) != 1 or "prime-link-route-trial" in text:
        raise RuntimeError("launcher is not the reviewed original")
    index = matches[0]
    line = lines[index]
    indent = line[:len(line) - len(line.lstrip())]
    trial_line = line.replace(ORIGINAL_PRELOAD,
        "PRIME_LINK_PROBE_SHM=" + SHM + " LD_PRELOAD=" + TRIAL +
        "/libprime-link-probe.so:" + TRIAL +
        "/libprime-link-output.so:/data/prime-unlimited/lib/libprime-ui-hook.so")
    trial_line = trial_line.replace("PRIME_LINK_PROBE_SHM=" + SHM,
        "PRIME_LINK_PROBE_SHM=" + SHM + " PRIME_LINK_TAP_SHM=" + OUTPUT_SHM)
    lines[index] = (indent + "if test -e " + MARKER + "; then\n" +
                    indent + "    rm -f " + MARKER + "\n" + trial_line +
                    indent + "else\n" + line + indent + "fi\n")
    return "".join(lines).encode("utf-8")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("check", "start", "select", "measure", "stop"))
    parser.add_argument("--device", required=True)
    parser.add_argument("--ssh-port", type=int, default=2222)
    parser.add_argument("--pair", type=int, choices=(0, 1, 2, 3))
    args = parser.parse_args()
    ssh_base = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6",
                "-p", str(args.ssh_port), "root@" + args.device]

    def ssh(command, data=None, timeout=20):
        result = subprocess.run(ssh_base + [command], input=data,
                                capture_output=True, timeout=timeout)
        if result.returncode:
            raise RuntimeError("JP24 command failed: " + result.stderr.decode(errors="replace")[-500:])
        return result.stdout

    if args.action in ("check", "start"):
        original = ssh("cat " + LAUNCHER)
        if sha(original) != EXPECTED_LAUNCHER:
            raise RuntimeError("launcher SHA-256 changed; review it before a live trial")
        modified = transformed(original)
        ssh("sh -n", modified)
        inodes = ssh("stat -c '%i' " + LAUNCHER + " " + LINK).decode().split()
        if len(inodes) != 2 or inodes[0] != inodes[1]:
            raise RuntimeError("Engine launcher hard link changed")
        if ssh("test -e " + TRIAL + " && echo exists || true").strip():
            raise RuntimeError("a trial directory already exists")
        if ssh("test -e /dev/shm/" + SHM[1:] + " && echo exists || true").strip():
            raise RuntimeError("a trial probe control already exists")
        if ssh("test -e /dev/shm/" + OUTPUT_SHM[1:] + " && echo exists || true").strip():
            raise RuntimeError("a trial output ring already exists")
        if ssh("systemctl is-active engine.service").strip() != b"active":
            raise RuntimeError("Engine is not active")
        if args.action == "check":
            print("preflight ok: launcher hash, hard link, Engine service, and trial path")
            print("reviewed modified SHA-256:", sha(modified))
            return

        with tempfile.TemporaryDirectory(prefix="prime-link-live-build-") as temporary:
            output = Path(temporary)
            env = dict(os.environ, ZIG_LOCAL_CACHE_DIR=str(output / "zig-cache"),
                       ZIG_GLOBAL_CACHE_DIR=str(output / "zig-cache"))
            library = output / "libprime-link-probe.so"
            subprocess.run(["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                            "-shared", "-fPIC", "-Wall", "-Wextra", "-Werror",
                            "-o", str(library), str(ROOT / "src/audio/input_probe.c"),
                            "-ldl", "-lrt"], check=True, env=env, timeout=90)
            output_library = output / "libprime-link-output.so"
            subprocess.run(["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                            "-shared", "-fPIC", "-Wall", "-Wextra", "-Werror",
                            "-o", str(output_library), str(ROOT / "src/audio/output_tap.c"),
                            "-ldl", "-lrt"], check=True, env=env, timeout=90)
            tone_meter = output / "tonemeter"
            subprocess.run(["go", "build", "-trimpath", "-o", str(tone_meter), "./cmd/tonemeter"],
                           cwd=ROOT / "src/peer", check=True, timeout=90,
                           env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0",
                                    GOCACHE=str(output / "go-cache")))
            meter = output / "probe-select"
            subprocess.run(["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                            "-Wall", "-Wextra", "-Werror", "-o", str(meter),
                            str(ROOT / "src/audio/probe_select.c"), "-lrt"],
                           check=True, env=env, timeout=90)
            restore = ("#!/bin/sh\nset -eu\n"
                       "test \"$(sha256sum " + TRIAL + "/original | cut -d' ' -f1)\" = " + EXPECTED_LAUNCHER + "\n"
                       "rm -f " + MARKER + "\n"
                       "if test -e /dev/shm/" + SHM[1:] + "; then " + TRIAL +
                       "/probe-select /dev/shm/" + SHM[1:] + " 0 || true; fi\n"
                       "cat " + TRIAL + "/original > " + LAUNCHER + "\n"
                       "systemctl restart engine.service\n"
                       "rm -f /dev/shm/" + SHM[1:] + " /dev/shm/" + OUTPUT_SHM[1:] + "\n"
                       "rm -rf " + TRIAL + "\n").encode()
            staged = False
            timer_armed = False
            modified_written = False
            try:
                ssh("umask 077; mkdir -m 700 " + TRIAL)
                staged = True
                for name, data in (("original", original), ("modified", modified),
                                   ("libprime-link-probe.so", library.read_bytes()),
                                   ("libprime-link-output.so", output_library.read_bytes()),
                                   ("probe-select", meter.read_bytes()),
                                   ("tonemeter", tone_meter.read_bytes()),
                                   ("restore.sh", restore)):
                    ssh("cat > " + TRIAL + "/" + name + "; chmod 700 " + TRIAL + "/" + name, data)
                hashes = ssh("sha256sum " + TRIAL + "/original " + TRIAL + "/modified").decode()
                if EXPECTED_LAUNCHER not in hashes or sha(modified) not in hashes:
                    raise RuntimeError("staged launcher hash mismatch")
                ssh("systemd-run --quiet --on-active=180s --unit=" + TIMER +
                    " /bin/sh " + TRIAL + "/restore.sh")
                timer_armed = True
                modified_written = True
                ssh("touch " + MARKER + "; cat " + TRIAL + "/modified > " + LAUNCHER +
                    "; test \"$(sha256sum " + LAUNCHER + " | cut -d' ' -f1)\" = " + sha(modified) +
                    "; systemctl restart engine.service", timeout=45)
                for _ in range(30):
                    if ssh("test -e /dev/shm/" + SHM[1:] + " -a -e /dev/shm/" + OUTPUT_SHM[1:] +
                           " && echo ready || true").strip() == b"ready":
                        print("live tap active; automatic restore timer: 180 seconds")
                        return
                    time.sleep(.5)
                raise RuntimeError("live probe control did not appear")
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
    elif args.action == "select":
        if args.pair is None:
            raise RuntimeError("--pair 0..3 required")
        output = ssh(TRIAL + "/probe-select /dev/shm/" + SHM[1:] +
                     " " + str(args.pair), timeout=10)
        print(output.decode().strip())
    elif args.action == "measure":
        output = ssh(TRIAL + "/tonemeter -path /dev/shm/" + OUTPUT_SHM[1:] +
                     " -duration 2s", timeout=15)
        print(output.decode().strip())
    else:
        ssh("/bin/sh " + TRIAL + "/restore.sh", timeout=45)
        ssh("systemctl stop " + TIMER + ".timer 2>/dev/null || true")
        print("original launcher and Engine restored; trial files removed")


if __name__ == "__main__":
    main()
