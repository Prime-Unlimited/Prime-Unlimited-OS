#!/usr/bin/env python3
import argparse
import hashlib
import json
import os
import stat
import subprocess
import tempfile
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--target", required=True, choices=("jc11s", "jp24"))
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    version = (ROOT / "VERSION").read_text().strip()
    profile = json.loads((ROOT / "src/platform" / f"{args.target}.json").read_text())
    args.output.mkdir(parents=True, exist_ok=True)
    destination = args.output / f"prime-link-v{version}-{args.target}.zip"
    files = {
        "prime-link/start.sh": (ROOT / "src/entrypoint.sh").read_bytes(),
        "prime-link/ui/DeckTelemetry.qml": (ROOT / "src/ui/DeckTelemetry.qml").read_bytes(),
        "prime-link/platform.json": (json.dumps(profile, sort_keys=True, separators=(",", ":")) + "\n").encode(),
    }
    if args.target == "jp24":
        with tempfile.TemporaryDirectory(prefix="prime-link-build-") as temporary:
            binary = Path(temporary) / "prime-linkd-aarch64"
            environment = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH="arm64")
            environment.setdefault("GOCACHE", str(Path(temporary) / "go-cache"))
            subprocess.run(
                ["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", str(binary), "./cmd/prime-linkd"],
                cwd=ROOT / "src/peer", env=environment, check=True,
            )
            files["prime-link/bin/prime-linkd-aarch64"] = binary.read_bytes()
    with zipfile.ZipFile(destination, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for path, data in sorted(files.items()):
            info = zipfile.ZipInfo(path, (2026, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | 0o600) << 16
            archive.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    digest = hashlib.sha256(destination.read_bytes()).hexdigest()
    print(json.dumps({"path": str(destination), "size": destination.stat().st_size, "sha256": digest}, sort_keys=True))


if __name__ == "__main__":
    main()
