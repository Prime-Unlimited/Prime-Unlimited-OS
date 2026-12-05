#ifndef PRIME_LINK_REMOTE_INPUT_RING_H
#define PRIME_LINK_REMOTE_INPUT_RING_H

#include <stdatomic.h>
#include <stddef.h>
#include <stdint.h>

#define PRIME_LINK_REMOTE_CAPACITY 16384u
#define PRIME_LINK_REMOTE_PREBUFFER 1024u
#define PRIME_LINK_REMOTE_MAX_BLOCK 1024u

struct prime_link_remote_ring {
    char magic[4];
    uint32_t version;
    uint32_t rate;
    uint32_t channels;
    uint32_t capacity;
    _Atomic uint32_t active;
    _Atomic uint64_t write_seq;
    _Atomic uint64_t write_guard;
    int32_t pcm[PRIME_LINK_REMOTE_CAPACITY * 2u];
};

struct prime_link_remote_reader {
    uint64_t cursor;
    uint32_t primed;
};

_Static_assert(offsetof(struct prime_link_remote_ring, active) == 20,
               "remote active offset");
_Static_assert(offsetof(struct prime_link_remote_ring, write_seq) == 24,
               "remote write sequence offset");
_Static_assert(offsetof(struct prime_link_remote_ring, write_guard) == 32,
               "remote write guard offset");
_Static_assert(offsetof(struct prime_link_remote_ring, pcm) == 40,
               "remote PCM offset");

void prime_link_remote_ring_init(struct prime_link_remote_ring *ring);
int prime_link_remote_ring_write(struct prime_link_remote_ring *ring,
                                 const int32_t *stereo, uint32_t frames);
/* Returns 1 for a complete block, 0 for silence. Never blocks. */
int prime_link_remote_ring_read(const struct prime_link_remote_ring *ring,
                                struct prime_link_remote_reader *reader,
                                int32_t *stereo, uint32_t frames);

#endif
