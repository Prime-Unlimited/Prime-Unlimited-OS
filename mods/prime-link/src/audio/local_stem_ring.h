#ifndef PRIME_LINK_LOCAL_STEM_RING_H
#define PRIME_LINK_LOCAL_STEM_RING_H

#include "observer_stem.h"
#include <stdatomic.h>
#include <stdint.h>

#define PRIME_LINK_STEM_CAPACITY 16384u

struct prime_link_stem_ring {
    char magic[4];
    uint16_t version;
    uint16_t channels;
    uint32_t rate;
    uint32_t frame_bytes;
    uint32_t capacity;
    _Atomic uint32_t active;
    _Atomic uint64_t write_seq;
    _Atomic uint64_t block_seq;
    _Atomic uint64_t guard;
    _Atomic uint64_t engine_generation;
    _Atomic uint32_t faulted;
    uint8_t reserved[4];
    int32_t pcm[PRIME_LINK_STEM_CAPACITY * 2];
};

/* The caller owns a private writable mapping. Invalid calibration, changed
 * generation, skipped or duplicate observer blocks close the output gate. */
void prime_link_stem_ring_init(struct prime_link_stem_ring *ring);
int prime_link_stem_ring_publish(struct prime_link_stem_ring *ring,
                                 const struct observer_record *observer,
                                 const struct prime_link_stem_gate *gate);
int prime_link_stem_ring_publish_at(struct prime_link_stem_ring *ring,
                                    const struct observer_record *observer,
                                    const struct prime_link_stem_gate *gate,
                                    uint64_t target);
void prime_link_stem_ring_deactivate(struct prime_link_stem_ring *ring);

#endif
