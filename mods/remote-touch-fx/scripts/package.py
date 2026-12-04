#!/usr/bin/env python3
import hashlib
import json
import os
import stat
import subprocess
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / "src"
VERSION = (ROOT / "VERSION").read_text().strip()

def build(target: str, output: Path) -> None:
    if target not in {"jc11s", "jp24"}:
        raise SystemExit("target must be jc11s or jp24")
    subprocess.run([str(SRC / "server" / "build.sh")], check=True)
    binary = SRC / "bin" / ("remote-touch-fx-armhf" if target == "jc11s" else "remote-touch-fx-aarch64")
    files = {
        "remote-touch-fx/start.sh": SRC / "entrypoint.sh",
        "remote-touch-fx/bin/server": binary,
        "remote-touch-fx/ui/RemoteTouchFxBridge.qml": SRC / "ui" / "RemoteTouchFxBridge.qml",
        "remote-touch-fx/ui/Panel.qml": SRC / "ui" / "Panel.qml",
        "remote-touch-fx/ui/tile.svg": SRC / "ui" / "tile.svg",
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for name, source in sorted(files.items()):
            info = zipfile.ZipInfo(name, (2020, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            mode = 0o755 if name.endswith("start.sh") or name.endswith("/server") else 0o644
            info.external_attr = (stat.S_IFREG | mode) << 16
            archive.writestr(info, source.read_bytes())
    digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    print(json.dumps({"target": target, "version": VERSION, "binarySha256": digest, "zip": str(output), "zipSha256": hashlib.sha256(output.read_bytes()).hexdigest()}))

if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: package.py jc11s|jp24 OUTPUT.zip")
    build(sys.argv[1], Path(sys.argv[2]))
