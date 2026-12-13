#include "local_stem_producer.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int prime_link_observer_local_stem(const struct observer_record *observer,
                                   const struct prime_link_stem_gate *gate,
                                   int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                   uint64_t *sequence) {
    if (observer->engine_generation != gate->engine_generation) return 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_FRAMES * 2; ++i) output[i] = 1234;
    *sequence = atomic_load(&observer->instance_calls[0]) - 1;
    return 1;
}

int prime_link_observer_local_stem_at(const struct observer_record *observer,
                                      const struct prime_link_stem_gate *gate,
                                      uint64_t target,
                                      int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                      uint64_t *sequence) {
    if (observer->engine_generation != gate->engine_generation || target == 0) return 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_FRAMES * 2; ++i) output[i] = 1234;
    *sequence = target;
    return 1;
}

int main(void) {
    struct observer_record *observer = calloc(1, sizeof(*observer));
    struct prime_link_stem_ring *ring = malloc(sizeof(*ring));
    if (!observer || !ring) return 1;
    memcpy(observer->magic, "PLD1", 4);
    observer->version = 5;
    observer->engine_generation = 42;
    for (unsigned i = 0; i < 4; ++i) atomic_store(&observer->instance_calls[i], 3);
    struct prime_link_stem_gate gate = {.engine_generation = 42,
                                       .excluded_channel_identity = 9};
    prime_link_stem_ring_init(ring);
    if (prime_link_stem_producer_step(ring, observer, &gate) != 1 ||
        atomic_load(&ring->write_seq) != 256) return 2;
    if (prime_link_stem_producer_step(ring, observer, &gate) != 0 ||
        atomic_load(&ring->write_seq) != 256) return 3;
    for (unsigned i = 0; i < 4; ++i) atomic_store(&observer->instance_calls[i], 4);
    if (prime_link_stem_producer_step(ring, observer, &gate) != 1 ||
        atomic_load(&ring->write_seq) != 512) return 4;
    for (unsigned i = 0; i < 4; ++i) atomic_store(&observer->instance_calls[i], 6);
    if (prime_link_stem_producer_step(ring, observer, &gate) != 1 ||
        atomic_load(&ring->write_seq) != 1024 ||
        atomic_load(&ring->block_seq) != 5) return 5;
    for (unsigned i = 0; i < 4; ++i)
        atomic_store(&observer->instance_calls[i], 6 + PRIME_LINK_PCM_BLOCKS);
    if (prime_link_stem_producer_step(ring, observer, &gate) != -1 ||
        atomic_load(&ring->active)) return 6;
    free(observer);
    free(ring);
    puts("local-stem-producer-test: ok");
    return 0;
}
