#!/usr/bin/env python3
import argparse
import json
import stat
import zipfile
from pathlib import Path, PurePosixPath

COMMON = {"prime-link/start.sh", "prime-link/ui/DeckTelemetry.qml", "prime-link/platform.json"}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("package", type=Path)
    parser.add_argument("--target", required=True, choices=("jc11s", "jp24"))
    args = parser.parse_args()
    with zipfile.ZipFile(args.package) as archive:
        names = archive.namelist()
        required = COMMON | ({"prime-link/bin/prime-linkd-aarch64"} if args.target == "jp24" else set())
        assert set(names) == required and len(names) == len(set(names))
        for info in archive.infolist():
            path = PurePosixPath(info.filename)
            assert not path.is_absolute() and ".." not in path.parts and not info.is_dir()
            assert stat.S_IMODE(info.external_attr >> 16) == 0o600
            assert info.file_size <= (16 * 1024 * 1024 if info.filename.startswith("prime-link/bin/") else 1024 * 1024)
        profile = json.loads(archive.read("prime-link/platform.json"))
        assert profile["model"].lower() == args.target
        assert profile["architecture"] == ("aarch64" if args.target == "jp24" else "armv7l")
        assert profile["abi"] == ("gnu" if args.target == "jp24" else "gnueabihf")
        qml = archive.read("prime-link/ui/DeckTelemetry.qml").decode()
        assert "import QtQuick 2.12" in qml and "import Planck 1.0" in qml
        assert "/GUI/Decks/ActiveDecks" in qml
        if args.target == "jp24":
            binary = archive.read("prime-link/bin/prime-linkd-aarch64")
            assert binary[:4] == b"\x7fELF" and binary[4] == 2 and binary[5] == 1
            assert binary[18:20] == bytes((183, 0))
    print(f"validated {args.package}")


if __name__ == "__main__":
    main()
