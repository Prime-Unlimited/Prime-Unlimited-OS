#include "observer_stem.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int main(void) {
    struct observer_record *r = calloc(1, sizeof(*r));
    if (r == 0) return 1;
    memcpy(r->magic, "PLD1", 4);
    r->version = 5;
    r->engine_generation = 123;
    for (unsigned i = 0; i < 4; ++i) {
        atomic_store(&r->instances[i], 11 + i);
        atomic_store(&r->instance_calls[i], 3);
        struct observer_pcm_block *slot = &r->pcm[i][2];
        slot->call = 2;
        slot->frames = PRIME_LINK_PCM_FRAMES;
        slot->left[0] = i == 3 ? 0.5f : 0.125f;
        slot->right[0] = slot->left[0];
        atomic_store(&slot->stamp, 4);
    }
    struct prime_link_stem_gate gate = {0};
    const uint32_t off[4] = {0, 0, 0, 112};
    const uint32_t on[4] = {0, 0, 0, 23727};
    if (!prime_link_observer_gate_from_pilot(r, off, on, &gate) ||
        gate.engine_generation != 123 || gate.excluded_channel_identity != 14)
        return 2;
    int32_t output[PRIME_LINK_PCM_FRAMES * 2];
    uint64_t sequence = 0;
    if (!prime_link_observer_local_stem(r, &gate, output, &sequence) ||
        sequence != 2 || output[0] != 805306368) return 3;
    if (!prime_link_observer_local_stem_at(r, &gate, 2, output, &sequence) ||
        sequence != 2 || output[0] != 805306368) return 7;
    if (prime_link_observer_local_stem_at(r, &gate, 1, output, &sequence)) return 8;
    gate.engine_generation = 124;
    if (prime_link_observer_local_stem(r, &gate, output, &sequence) ||
        sequence != 0 || output[0] != 0) return 4;
    gate.engine_generation = 123;
    atomic_store(&r->instance_calls[0], 5);
    if (prime_link_observer_local_stem(r, &gate, output, &sequence) ||
        output[0] != 0) return 5;
    atomic_store(&r->instance_calls[0], 3);
    const uint32_t ambiguous[4] = {0, 18000, 0, 23727};
    if (prime_link_observer_gate_from_pilot(r, off, ambiguous, &gate) ||
        gate.engine_generation != 0 || gate.excluded_channel_identity != 0)
        return 6;
    free(r);
    puts("observer-stem-test: ok");
    return 0;
}
