#include "local_stem_ring.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static uint64_t next_sequence = 2;
static int healthy = 1;
int prime_link_observer_local_stem(const struct observer_record *observer,
                                   const struct prime_link_stem_gate *gate,
                                   int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                   uint64_t *sequence) {
    if (!healthy || observer->engine_generation != gate->engine_generation) return 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_FRAMES * 2; ++i) output[i] = 1234;
    *sequence = next_sequence;
    return 1;
}

int prime_link_observer_local_stem_at(const struct observer_record *observer,
                                      const struct prime_link_stem_gate *gate,
                                      uint64_t target,
                                      int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                      uint64_t *sequence) {
    next_sequence = target;
    return prime_link_observer_local_stem(observer, gate, output, sequence);
}

int main(void) {
    struct prime_link_stem_ring *ring = malloc(sizeof(*ring));
    struct observer_record observer = {.engine_generation = 42};
    struct prime_link_stem_gate gate = {.engine_generation = 42,
                                       .excluded_channel_identity = 9};
    if (!ring) return 1;
    prime_link_stem_ring_init(ring);
    if (atomic_load(&ring->active) ||
        !prime_link_stem_ring_publish(ring, &observer, &gate) ||
        !atomic_load(&ring->active) || atomic_load(&ring->write_seq) != 256 ||
        ring->pcm[0] != 1234) return 2;
    next_sequence = 3;
    if (!prime_link_stem_ring_publish(ring, &observer, &gate) ||
        atomic_load(&ring->write_seq) != 512) return 3;
    next_sequence = 5;
    if (prime_link_stem_ring_publish(ring, &observer, &gate) ||
        atomic_load(&ring->active) || !atomic_load(&ring->faulted)) return 4;
    next_sequence = 4;
    if (prime_link_stem_ring_publish(ring, &observer, &gate) ||
        atomic_load(&ring->active)) return 7;
    healthy = 0;
    if (prime_link_stem_ring_publish(ring, &observer, &gate) ||
        atomic_load(&ring->active)) return 5;
    healthy = 1;
    gate.engine_generation = 43;
    if (prime_link_stem_ring_publish(ring, &observer, &gate) ||
        atomic_load(&ring->active)) return 6;
    free(ring);
    puts("local-stem-ring-test: ok");
    return 0;
}
