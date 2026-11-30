#!/usr/bin/env python3
"""Temporary JP24-to-workstation deck exchange; never touches Engine or Modloader."""

import argparse
import json
import os
from pathlib import Path
import secrets
import shlex
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--device", required=True)
    parser.add_argument("--ssh-port", type=int, default=2222)
    args = parser.parse_args()
    token = secrets.token_hex(32)
    remote_base = "/tmp/prime-link-direct-" + secrets.token_hex(6)
    ssh_base = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6",
                "-p", str(args.ssh_port), "root@" + args.device]
    local_process = None

    def ssh(command, payload=None):
        result = subprocess.run(ssh_base + [command], input=payload,
                                capture_output=True, timeout=15)
        if result.returncode:
            raise RuntimeError("device SSH command failed")
        return result.stdout

    def local(method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Authorization": "Bearer " + token}
        if data is not None:
            headers["Content-Type"] = "application/json"
        request = urllib.request.Request("http://127.0.0.1:8788" + path,
                                         data=data, headers=headers, method=method)
        with urllib.request.urlopen(request, timeout=2) as response:
            content = response.read()
        return json.loads(content) if content else None

    def remote(method, path, body=None):
        command = ("curl -fsS --max-time 3 -X " + method + " -H " +
                   shlex.quote("Authorization: Bearer " + token))
        if body is not None:
            command += (" -H 'Content-Type: application/json' --data-binary " +
                        shlex.quote(json.dumps(body)))
        content = ssh(command + " http://127.0.0.1:8788" + path).strip()
        return json.loads(content) if content else None

    def phase(call):
        try:
            state = call("GET", "/v1/session")
            return state["phase"] + (": " + state["error"] if state["error"] else "")
        except Exception:
            return "unavailable"

    try:
        with tempfile.TemporaryDirectory(prefix="prime-link-direct-") as temporary:
            temporary = Path(temporary)
            local_binary = temporary / "prime-linkd-local"
            device_binary = temporary / "prime-linkd-arm64"
            subprocess.run(["go", "build", "-trimpath", "-o", str(local_binary),
                            "./cmd/prime-linkd"], cwd=ROOT / "src/peer", check=True)
            subprocess.run(["go", "build", "-trimpath", "-o", str(device_binary),
                            "./cmd/prime-linkd"], cwd=ROOT / "src/peer", check=True,
                           env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0"))
            ssh("umask 077; cat > " + remote_base + ".bin; chmod 700 " + remote_base + ".bin",
                device_binary.read_bytes())
            local_process = subprocess.Popen([str(local_binary), "--managed"],
                                             stdin=subprocess.PIPE, stdout=subprocess.DEVNULL,
                                             stderr=subprocess.DEVNULL)
            credentials = json.dumps({"brokerToken": token}).encode()
            local_process.stdin.write(credentials)
            local_process.stdin.close()
            ssh("umask 077; cat > " + remote_base + ".json; " + remote_base +
                ".bin --managed < " + remote_base + ".json > " + remote_base +
                ".log 2>&1 & echo $! > " + remote_base + ".pid", credentials)
            local_pin = device_pin = None
            for _ in range(30):
                try:
                    local_pin = local("GET", "/v1/identity")["fingerprint"]
                    device_pin = remote("GET", "/v1/identity")["fingerprint"]
                    break
                except Exception:
                    time.sleep(.2)
            if not local_pin or not device_pin:
                raise RuntimeError("identity endpoints did not start")
            remote("POST", "/v1/host", {"address": "0.0.0.0:8789", "peerFingerprint": local_pin})
            local("POST", "/v1/join", {"address": args.device + ":8789", "peerFingerprint": device_pin})
            for _ in range(30):
                if phase(local) == "connected" and phase(remote) == "connected":
                    break
                time.sleep(.2)
            else:
                raise RuntimeError("TLS session did not connect: " + phase(local) + " / " + phase(remote))
            local("POST", "/v1/decks", {"decks": [{"deck": 1, "title": "Local Test", "bpm": 123.4}]})
            remote("POST", "/v1/decks", {"decks": [{"deck": 2, "title": "JP24 Test", "bpm": 117.4}]})
            local_seen = device_seen = False
            for _ in range(25):
                try:
                    decks = local("GET", "/v1/remote")["status"]["decks"]
                    local_seen = decks[0]["title"] == "JP24 Test" and decks[0]["bpm"] == 117.4
                except Exception:
                    pass
                try:
                    decks = remote("GET", "/v1/remote")["status"]["decks"]
                    device_seen = decks[0]["title"] == "Local Test" and decks[0]["bpm"] == 123.4
                except Exception:
                    pass
                if local_seen and device_seen:
                    break
                time.sleep(.2)
            print("local:", phase(local), "device:", phase(remote))
            print("deck exchange:", "local received" if local_seen else "local missing",
                  "/", "device received" if device_seen else "device missing")
            if not (local_seen and device_seen):
                raise RuntimeError("bidirectional deck exchange failed")
    finally:
        if local_process is not None:
            local_process.terminate()
            try:
                local_process.wait(timeout=3)
            except subprocess.TimeoutExpired:
                local_process.kill()
                local_process.wait()
        try:
            ssh("if test -f " + remote_base + ".pid; then kill $(cat " + remote_base +
                ".pid) 2>/dev/null || true; fi; rm -f " + remote_base +
                ".bin " + remote_base + ".json " + remote_base + ".log " + remote_base + ".pid")
        except Exception:
            print("remote cleanup requires checking")


if __name__ == "__main__":
    main()
