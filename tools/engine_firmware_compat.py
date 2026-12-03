#!/usr/bin/env python3
"""Read-only compatibility gate for an extracted JC11S Engine OS rootfs."""
import argparse
import ctypes
import hashlib
import json
from pathlib import Path
import re


ENGINE_CALL = re.compile(rb"(?m)^[ \t]*/usr/Engine/Engine -d0(?:[ \t]|$)")
QML_NAMES = ("EmbeddedMain.qml", "ControlCenterTab.qml", "Version.qml", "AboutTabContent.qml")
ANCHOR = b"""        PageCacheInfo {
            anchors {
                right: parent.right
                bottom: parent.bottom
                margins: 5
            }
        }"""
REPLACEMENT = b'        Loader{anchors.fill:parent;source:"file:/data/O"}'
SHORTCUT_COMMENT = b"""    // Note: Most of these shortcuts are filtered out for non-INTERNAL builds
    // If you want to enable a shortcut for all build types, you need to add them
    // into the existing list in EmbeddedShortcutFilter.cpp"""
ZSTD_MAGIC = b"\x28\xb5\x2f\xfd"


class Zstd:
    def __init__(self):
        self.lib = ctypes.CDLL("libzstd.so.1")
        self.lib.ZSTD_findFrameCompressedSize.argtypes = [ctypes.c_void_p, ctypes.c_size_t]
        self.lib.ZSTD_findFrameCompressedSize.restype = ctypes.c_size_t
        self.lib.ZSTD_getFrameContentSize.argtypes = [ctypes.c_void_p, ctypes.c_size_t]
        self.lib.ZSTD_getFrameContentSize.restype = ctypes.c_ulonglong
        self.lib.ZSTD_decompress.argtypes = [ctypes.c_void_p, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_size_t]
        self.lib.ZSTD_decompress.restype = ctypes.c_size_t
        self.lib.ZSTD_compressBound.argtypes = [ctypes.c_size_t]
        self.lib.ZSTD_compressBound.restype = ctypes.c_size_t
        self.lib.ZSTD_compress.argtypes = [ctypes.c_void_p, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_size_t, ctypes.c_int]
        self.lib.ZSTD_compress.restype = ctypes.c_size_t
        self.lib.ZSTD_isError.argtypes = [ctypes.c_size_t]
        self.lib.ZSTD_isError.restype = ctypes.c_uint

    def frames(self, blob):
        offset = 0
        while (offset := blob.find(ZSTD_MAGIC, offset)) >= 0:
            source = ctypes.create_string_buffer(blob[offset:])
            compressed = self.lib.ZSTD_findFrameCompressedSize(source, len(blob) - offset)
            raw_size = self.lib.ZSTD_getFrameContentSize(source, len(blob) - offset)
            offset += len(ZSTD_MAGIC)
            if self.lib.ZSTD_isError(compressed) or raw_size in (2**64 - 1, 2**64 - 2) or raw_size > 50_000_000:
                continue
            output = ctypes.create_string_buffer(raw_size)
            got = self.lib.ZSTD_decompress(output, raw_size, source, compressed)
            if got == raw_size:
                yield offset - len(ZSTD_MAGIC), compressed, output.raw[:got]

    def compressed_size(self, raw):
        source = ctypes.create_string_buffer(raw)
        capacity = self.lib.ZSTD_compressBound(len(raw))
        output = ctypes.create_string_buffer(capacity)
        got = self.lib.ZSTD_compress(output, capacity, source, len(raw), 19)
        if self.lib.ZSTD_isError(got):
            raise RuntimeError("zstd recompression failed")
        return got


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def analyze(root):
    engine_path = root / "Engine"
    launcher_path = root / "Scripts/engine"
    runengine_path = root / "Scripts/runengine"
    for path in (engine_path, launcher_path, runengine_path):
        if not path.is_file():
            raise SystemExit(f"missing extracted firmware file: {path}")
    engine = engine_path.read_bytes()
    launcher = launcher_path.read_bytes()
    runengine = runengine_path.read_bytes()
    if len(ENGINE_CALL.findall(launcher)) != 1:
        raise SystemExit("launcher must contain exactly one recognizable Engine invocation")
    if len(engine) < 20 or engine[:4] != b"\x7fELF" or engine[4] != 1 or int.from_bytes(engine[18:20], "little") != 40:
        raise SystemExit("Engine is not the expected ELF32 ARM binary")
    for symbol in (b"snd_pcm_readi", b"snd_pcm_writei", b"_Z21qRegisterResourceDataiPKhS0_S0_"):
        if symbol not in engine:
            raise SystemExit(f"required Engine import missing: {symbol.decode()}")
    missing = [name for name in QML_NAMES if name.encode("utf-16-be") not in engine]
    if missing:
        raise SystemExit("required QML resources missing: " + ", ".join(missing))

    zstd = Zstd()
    matches = []
    for offset, compressed, raw in zstd.frames(engine):
        anchor = raw.find(ANCHOR)
        if anchor < 0:
            continue
        patched = bytearray(raw)
        patched[anchor:anchor + len(ANCHOR)] = b" " * len(ANCHOR)
        patched[anchor:anchor + len(REPLACEMENT)] = REPLACEMENT
        comment = patched.find(SHORTCUT_COMMENT)
        if comment >= 0:
            for index in range(comment, comment + len(SHORTCUT_COMMENT)):
                if patched[index] != 10:
                    patched[index] = 32
        recompressed = zstd.compressed_size(bytes(patched))
        matches.append({
            "offset": offset,
            "compressedBytes": compressed,
            "uncompressedBytes": len(raw),
            "patchedCompressedBytes": recompressed,
            "fitsOriginalSlot": recompressed <= compressed,
        })
    if len(matches) != 1:
        raise SystemExit(f"expected one EmbeddedMain anchor, found {len(matches)}")
    if not matches[0]["fitsOriginalSlot"]:
        raise SystemExit("patched EmbeddedMain resource exceeds its firmware slot")
    return {
        "schemaVersion": 1,
        "compatible": True,
        "engine": {"sha256": sha256(engine), "bytes": len(engine), "elf": "ELF32 ARM"},
        "launcher": {"sha256": sha256(launcher), "bytes": len(launcher), "engineInvocations": 1},
        "runengine": {"sha256": sha256(runengine), "bytes": len(runengine)},
        "imports": ["snd_pcm_readi", "snd_pcm_writei", "qRegisterResourceData"],
        "qmlResources": list(QML_NAMES),
        "embeddedMain": matches[0],
    }


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("root", type=Path, help="directory containing Engine and Scripts/{engine,runengine}")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    encoded = json.dumps(analyze(args.root), indent=2, sort_keys=True) + "\n"
    if args.output:
        args.output.write_text(encoded, encoding="utf-8")
    else:
        print(encoded, end="")


if __name__ == "__main__":
    main()
