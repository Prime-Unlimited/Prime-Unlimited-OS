#ifndef PRIME_LINK_DECK_RENDER_OBSERVER_H
#define PRIME_LINK_DECK_RENDER_OBSERVER_H

#include <stdatomic.h>
#include <stdint.h>

struct observer_record {
    char magic[4];
    uint32_t version;
    _Atomic uint64_t calls;
    _Atomic uint64_t instances[16];
    _Atomic uint64_t instance_calls[16];
    _Atomic uint32_t peak_ppm[16];
    _Atomic uint32_t last_channels;
    _Atomic uint32_t last_frames;
    uint8_t reserved[40];
    _Atomic uint64_t source_vtable[16];
    _Atomic uint32_t source_count[16];
    _Atomic uint64_t source_type_hash[16];
};

int prime_link_observer_test_install(void **entry, void *expected,
                                     struct observer_record *output);

#endif
