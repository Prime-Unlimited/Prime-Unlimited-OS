#include "observer_stem.h"
#include "channel_calibration.h"

#include <string.h>

int prime_link_observer_gate_from_pilot(const struct observer_record *record,
                                        const uint32_t off[4],
                                        const uint32_t on[4],
                                        struct prime_link_stem_gate *gate) {
    if (gate == 0) return 0;
    *gate = (struct prime_link_stem_gate){0};
    if (record == 0 || memcmp(record->magic, "PLD1", 4) != 0 ||
        record->version != 5 || record->engine_generation == 0) return 0;
    int selected = prime_link_find_pilot_channel(off, on, 4);
    if (selected < 0) return 0;
    uint64_t identity = atomic_load_explicit(&record->instances[selected],
                                              memory_order_acquire);
    if (identity == 0) return 0;
    for (unsigned i = 0; i < 4; ++i) {
        uint64_t other = atomic_load_explicit(&record->instances[i],
                                               memory_order_acquire);
        if (other == 0 || (i != (unsigned)selected && other == identity)) return 0;
    }
    gate->engine_generation = record->engine_generation;
    gate->excluded_channel_identity = identity;
    return 1;
}

int prime_link_observer_local_stem_at(const struct observer_record *record,
                                      const struct prime_link_stem_gate *gate,
                                      uint64_t target,
                                      int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                      uint64_t *sequence) {
    if (output == 0) return 0;
    memset(output, 0, PRIME_LINK_PCM_FRAMES * 2 * sizeof(*output));
    if (sequence != 0) *sequence = 0;
    if (record == 0 || gate == 0 || memcmp(record->magic, "PLD1", 4) != 0 ||
        record->version != 5 || record->engine_generation == 0 ||
        gate->engine_generation != record->engine_generation || target == 0) return 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        uint64_t calls = atomic_load_explicit(&record->instance_calls[i],
                                               memory_order_acquire);
        if (calls <= target || calls - target >= PRIME_LINK_PCM_BLOCKS) return 0;
    }
    struct observer_pcm_copy copy[PRIME_LINK_PCM_CHANNELS];
    struct prime_link_channel_block blocks[PRIME_LINK_PCM_CHANNELS];
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        if (!prime_link_observer_pcm_copy(record, i, target, &copy[i])) return 0;
        blocks[i] = (struct prime_link_channel_block){
            .engine_generation = record->engine_generation,
            .channel_identity = atomic_load_explicit(&record->instances[i],
                                                      memory_order_acquire),
            .sequence = copy[i].call,
            .frames = copy[i].frames,
            .left = copy[i].left,
            .right = copy[i].right,
        };
    }
    if (!prime_link_make_local_stem(output, PRIME_LINK_PCM_FRAMES * 2,
                                    blocks, gate)) return 0;
    if (sequence != 0) *sequence = target;
    return 1;
}

int prime_link_observer_local_stem(const struct observer_record *record,
                                   const struct prime_link_stem_gate *gate,
                                   int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                   uint64_t *sequence) {
    if (record == 0) return 0;
    uint64_t newest = UINT64_MAX;
    uint64_t oldest = 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        uint64_t calls = atomic_load_explicit(&record->instance_calls[i],
                                               memory_order_acquire);
        if (calls < 2) return 0;
        if (calls < newest) newest = calls;
        if (calls > oldest) oldest = calls;
    }
    if (oldest - newest > 1) return 0;
    /* A callback increments its counter before publishing PCM; the previous
     * call is complete on every channel, even while the next block renders. */
    return prime_link_observer_local_stem_at(record, gate, newest - 1,
                                             output, sequence);
}
