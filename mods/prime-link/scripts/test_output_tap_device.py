#!/usr/bin/env python3
"""Build and run the passive output tap against fake ALSA on JP24."""

import argparse
import os
from pathlib import Path
import secrets
import subprocess
import tempfile

SOURCE = Path(__file__).resolve().parents[1] / "src/audio"
PEER = SOURCE.parent / "peer"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--device", required=True)
    parser.add_argument("--ssh-port", type=int, default=2222)
    args = parser.parse_args()
    ssh_base = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6",
                "-p", str(args.ssh_port), "root@" + args.device]
    suffix = secrets.token_hex(6)
    remote_dir = "/tmp/prime-link-output-test-" + suffix
    shm_name = "/prime-link-output-test-" + suffix

    def ssh(command, payload=None):
        result = subprocess.run(ssh_base + [command], input=payload,
                                capture_output=True, timeout=15)
        if result.returncode:
            raise RuntimeError((result.stdout + result.stderr).decode(errors="replace")[-1000:])
        return result.stdout.decode(errors="replace")

    try:
        with tempfile.TemporaryDirectory(prefix="prime-link-audio-build-") as temporary:
            output = Path(temporary)
            environment = dict(os.environ, ZIG_LOCAL_CACHE_DIR=str(output / "cache"),
                               ZIG_GLOBAL_CACHE_DIR=str(output / "cache"))
            recipes = (
                ("libprime-link-output.so", "output_tap.c", ["-shared", "-fPIC", "-ldl", "-lrt"]),
                ("libfake-pcm.so", "fake_pcm.c", ["-shared", "-fPIC"]),
                ("output-tap-test", "output_tap_test.c", ["-L" + str(output), "-lfake-pcm", "-lrt"]),
            )
            for binary, source, options in recipes:
                command = (["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                            "-Wall", "-Wextra", "-Werror", "-o", str(output / binary),
                            str(SOURCE / source)] + options)
                subprocess.run(command, check=True, env=environment, timeout=90)
            subprocess.run(["go", "test", "-c", "-o", str(output / "output-ring-test"), "./audio"],
                           cwd=PEER, check=True, timeout=90,
                           env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0",
                                    GOCACHE=str(output / "go-cache")))
            subprocess.run(["go", "build", "-o", str(output / "ringmeter"), "./cmd/ringmeter"],
                           cwd=PEER, check=True, timeout=90,
                           env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0",
                                    GOCACHE=str(output / "go-cache")))
            ssh("umask 077; mkdir " + remote_dir)
            for binary in [recipe[0] for recipe in recipes] + ["output-ring-test", "ringmeter"]:
                ssh("cat > " + remote_dir + "/" + binary + "; chmod 700 " +
                    remote_dir + "/" + binary, (output / binary).read_bytes())
            result = ssh("PRIME_LINK_TAP_TEST=1 PRIME_LINK_TAP_SHM=" + shm_name +
                         " LD_LIBRARY_PATH=" + remote_dir +
                         " LD_PRELOAD=" + remote_dir + "/libprime-link-output.so " +
                         remote_dir + "/output-tap-test")
            print(result.strip())
            result = ssh(remote_dir + "/ringmeter -path /dev/shm/" + shm_name[1:] + " -duration 100ms")
            print("ringmeter:", result.strip())
            result = ssh("PRIME_LINK_TAP_DEVICE_SHM=/dev/shm/" + shm_name[1:] +
                         " " + remote_dir + "/output-ring-test -test.v")
            print(result.strip())
    finally:
        ssh("rm -rf " + remote_dir + "; rm -f /dev/shm/" + shm_name[1:])


if __name__ == "__main__":
    main()
