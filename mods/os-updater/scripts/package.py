#!/usr/bin/env python3
import hashlib, stat, zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
REPO = ROOT.parents[1]
FILES = {
    "os-updater/start.sh": ROOT / "src/entrypoint.sh",
    "os-updater/ui/UpdatePopup.qml": ROOT / "src/ui/UpdatePopup.qml",
}

def build(destination: Path) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(destination, "w") as archive:
        for path, source in sorted(FILES.items()):
            data = source.read_bytes().replace(b"\r\n", b"\n")
            info = zipfile.ZipInfo(path, (2026, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | 0o600) << 16
            archive.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    blob = destination.read_bytes()
    print(destination.name, len(blob), hashlib.sha256(blob).hexdigest())

def main() -> None:
    version = (ROOT / "VERSION").read_text(encoding="utf-8").replace("\r", "").strip()
    out = REPO / "mods" / "development" / "os-updater" / version
    for name in ("jc11s.zip", "jp24.zip"):
        build(out / name)

if __name__ == "__main__":
    main()
