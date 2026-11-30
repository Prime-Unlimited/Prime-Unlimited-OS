#ifndef PRIME_LINK_OUTPUT_TAP_H
#define PRIME_LINK_OUTPUT_TAP_H

#include <stdatomic.h>
#include <stdint.h>

#define PRIME_LINK_OUTPUT_MAGIC "PLO1"
#define PRIME_LINK_OUTPUT_FRAMES 16384u
#define PRIME_LINK_OUTPUT_CHANNELS 8u
#define PRIME_LINK_OUTPUT_RATE 44100u
#define PRIME_LINK_OUTPUT_FRAME_BYTES 32u

struct prime_link_output_header {
    char magic[4];
    uint16_t abi;
    uint16_t channels;
    uint32_t rate;
    uint32_t frame_bytes;
    uint32_t capacity;
    uint32_t reserved0;
    _Atomic uint64_t write_seq;
    _Atomic uint64_t drops;
    _Atomic uint64_t write_guard;
    uint8_t reserved[16];
};

_Static_assert(sizeof(struct prime_link_output_header) == 64, "output ring header");

#endif
