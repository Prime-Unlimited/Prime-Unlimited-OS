import json
import socket
import subprocess
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

def request(path, data=None):
    req = urllib.request.Request("http://127.0.0.1:9139" + path, data=data, method="POST" if data is not None else "GET")
    return json.load(urllib.request.urlopen(req, timeout=2))

def test_discovery_pairing_and_bridge(tmp_path):
    subprocess.run(["python3", str(ROOT / "src/server/embed.py")], check=True)
    binary = tmp_path / "server"
    subprocess.run(["gcc", "-O2", "-std=c11", "-Wall", "-Wextra", "-Werror", str(ROOT / "src/server/main.c"), "-o", str(binary)], check=True)
    process = subprocess.Popen([str(binary)])
    try:
        time.sleep(.1)
        udp = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); udp.settimeout(2)
        udp.sendto(b"PU_TOUCH_FX_DISCOVER_V1", ("127.0.0.1", 9138))
        assert json.loads(udp.recvfrom(2048)[0])["service"] == "remote-touch-fx"
        code = request("/v1/pair/start", b"")["code"]
        token = request("/v1/pair", json.dumps({"code": code}).encode())["token"]
        assert len(token) == 64
        pairing = request("/v1/pair/status")
        assert pairing["paired"] and pairing["address"] == "127.0.0.1"
        command = {"type": "xy", "x": .2, "y": .8, "active": True}
        assert request("/v1/control?token=" + token, json.dumps(command).encode())["accepted"]
        assert request("/v1/bridge/poll") == command
        request("/v1/bridge/state", b'{"effect":"Filter"}')
        state = request("/v1/state?token=" + token)
        assert state["bridgeOnline"] and state["effect"] == "Filter"
    finally:
        process.terminate(); process.wait(timeout=2)
