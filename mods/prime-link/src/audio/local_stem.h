#ifndef PRIME_LINK_LOCAL_STEM_H
#define PRIME_LINK_LOCAL_STEM_H

#include <stddef.h>
#include <stdint.h>

struct prime_link_channel_block {
    uint64_t engine_generation;
    uint64_t channel_identity;
    uint64_t sequence;
    uint32_t frames;
    const float *left;
    const float *right;
};

struct prime_link_stem_gate {
    uint64_t engine_generation;
    uint64_t excluded_channel_identity;
};

/* Interleaved S32_LE. Returns zero and clears a valid bounded output buffer
 * on any unsafe channel input. This is offline scaffolding, not an active tap. */
int prime_link_make_local_stem(int32_t *output, size_t output_samples,
                               const struct prime_link_channel_block blocks[4],
                               const struct prime_link_stem_gate *gate);

#endif
