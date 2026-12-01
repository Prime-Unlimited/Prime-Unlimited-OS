#!/usr/bin/env python3
"""Read-only fingerprint check for the JP24 TrackDeck render candidate.

This does not patch, preload, or execute Engine code. It intentionally refuses
other builds until their virtual function table and render path are reviewed.
"""

import argparse
import hashlib
from pathlib import Path
import struct

ENGINE_SHA256 = "63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed"
RELOCATION_OFFSET = 0xD6480
VTABLE_ENTRY = 0x2CC7C78
RENDER_ENTRY = 0xF09070
CHECK_WORDS = {
    RENDER_ENTRY: 0xD503233F,  # paciasp
    0xF0908C: 0xAA0003F4,    # mov x20, x0
    0xF090A8: 0xAA0403F6,    # mov x22, x4
    0xF093A4: 0xBC3A6800,    # store first output float
    0xF093BC: 0xBC3A6800,    # store second output float
}


def inspect(path: Path) -> None:
    data = path.read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    if digest != ENGINE_SHA256:
        raise ValueError(f"unsupported Engine SHA-256: {digest}")
    relocation_address, relocation_info, target = struct.unpack_from(
        "<QQq", data, RELOCATION_OFFSET
    )
    if (relocation_address, relocation_info, target) != (VTABLE_ENTRY, 0x403, RENDER_ENTRY):
        raise ValueError("TrackDeck virtual function relocation changed")
    for offset, expected in CHECK_WORDS.items():
        if struct.unpack_from("<I", data, offset)[0] != expected:
            raise ValueError(f"render signature changed at 0x{offset:x}")
    print(f"JP24 Engine {digest}")
    print(f"TrackDeck render candidate 0x{RENDER_ENTRY:x}; vtable entry 0x{VTABLE_ENTRY:x}")
    print("Static fingerprint only; ABI and safe runtime tap remain unverified")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path, help="read-only copy of JP24 Engine ELF")
    args = parser.parse_args()
    try:
        inspect(args.engine)
    except (OSError, ValueError, struct.error) as error:
        parser.exit(1, f"Engine render candidate rejected: {error}\n")


if __name__ == "__main__":
    main()
