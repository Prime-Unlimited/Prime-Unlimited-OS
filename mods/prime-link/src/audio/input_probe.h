#ifndef PRIME_LINK_INPUT_PROBE_H
#define PRIME_LINK_INPUT_PROBE_H

#include <stdatomic.h>
#include <stdint.h>

struct prime_link_probe_control {
    char magic[4];
    uint32_t version;
    _Atomic uint32_t pair; /* 0=off, 1=channels 1/2, 2=3/4, 3=5/6 */
    uint8_t reserved[52];
};

_Static_assert(sizeof(struct prime_link_probe_control) == 64, "probe control size");

#endif
