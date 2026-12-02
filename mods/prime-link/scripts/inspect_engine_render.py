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
MIXER_VTABLE_ENTRY = 0x2CB3798
MIXER_ENTRY = 0x17E1CE0
CHECK_WORDS = {
    RENDER_ENTRY: 0xD503233F,  # paciasp
    0xF0908C: 0xAA0003F4,    # mov x20, x0
    0xF090A8: 0xAA0403F6,    # mov x22, x4
    0xF093A4: 0xBC3A6800,    # store first output float
    0xF093BC: 0xBC3A6800,    # store second output float
    0xD67B48: 0x52800043,    # two output channels at a virtual render call
    0xD67B54: 0x2A1503E5,    # frame count from w21 into w5
    0xD67B58: 0xAA1403E4,    # channel-buffer object from x20 into x4
    0xD67B5C: 0xF9401048,    # virtual method at vtable + 0x20
    0xD67B68: 0xD63F0100,    # call virtual method
    0xD67950: 0x1E212800,    # later float addition to a mix buffer
    0xDFE9F4: 0xF9002A96,    # store MixerChannel vector base at mixer + 0x50
    0xDFEA1C: 0xF80086D3,    # append MixerChannel pointer to vector
    0xDFEA88: 0xF9000260,    # assign MixerChannel vtable to new object
    0xD67B3C: 0xF9400260,    # load channel object from render vector
    0xD67B70: 0x91002273,    # advance render vector by one pointer
    MIXER_ENTRY: 0xD503233F, # MixerChannel::audio prologue
    0x17E1D08: 0xAA0403F8,   # MixerChannel output buffer argument
    0x17E1D50: 0x97FFFC77,   # call into channel gain/mix routine
    0x17E1D5C: 0x910282A1,   # MixerChannel source vector at self+0xa0
    0x17E1D60: 0x9102E2A0,   # alternate source vector at self+0xb8
    0x17E1D78: 0x9A811000,   # choose active source vector
    0x17E1DD0: 0xF9400274,   # first pointer in 16-byte source record
    0x17E1030: 0x1F010040,   # multiply source by gain, add to output
    0x17E1038: 0xBC207820,   # write processed float to output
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
    mixer_relocation = struct.unpack_from("<QQq", data, 0xA5418)
    if mixer_relocation != (MIXER_VTABLE_ENTRY, 0x403, MIXER_ENTRY):
        raise ValueError("MixerChannel virtual function relocation changed")
    line_in_relocation = struct.unpack_from("<QQq", data, 0xA4728)
    if line_in_relocation != (0x2CB3288, 0x403, MIXER_ENTRY):
        raise ValueError("LineInChannel virtual function relocation changed")
    if data[0x2422720:0x242272B] != b"9TrackDeck\0":
        raise ValueError("TrackDeck RTTI name changed")
    if data[0x2421EB0:0x2421EBF] != b"12MixerChannel\0":
        raise ValueError("MixerChannel RTTI name changed")
    for offset, expected in CHECK_WORDS.items():
        if struct.unpack_from("<I", data, offset)[0] != expected:
            raise ValueError(f"render signature changed at 0x{offset:x}")
    print(f"JP24 Engine {digest}")
    print(f"TrackDeck render candidate 0x{RENDER_ENTRY:x}; vtable entry 0x{VTABLE_ENTRY:x}")
    print(f"MixerChannel render candidate 0x{MIXER_ENTRY:x}; vtable entry 0x{MIXER_VTABLE_ENTRY:x}")
    print("Separate LineInChannel vtable 0x2cb3288; channel gain/mix 0x17e0f2c")
    print("Render dispatch candidate 0xd67b5c; later float mix 0xd67950")
    print("MixerChannel constructor vector at mixer +0x50; render vector traversal at 0xd67b3c")
    print("MixerChannel source vectors at +0xa0/+0xb8; first source at record +0")
    print("Static fingerprint only; dispatch target and safe runtime tap remain unverified")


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
