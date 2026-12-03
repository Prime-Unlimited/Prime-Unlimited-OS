#include "local_stem.h"

#include <math.h>
#include <string.h>

static int32_t s32(double sample) {
    double scaled = sample * 2147483648.0;
    if (scaled >= 2147483647.0) return INT32_MAX;
    if (scaled <= -2147483648.0) return INT32_MIN;
    return (int32_t)scaled;
}

int prime_link_make_local_stem(int32_t *output, size_t output_samples,
                               const struct prime_link_channel_block blocks[4],
                               const struct prime_link_stem_gate *gate) {
    if (output == 0 || output_samples == 0 || output_samples > 2048) return 0;
    memset(output, 0, output_samples * sizeof(*output));
    if (blocks == 0 || gate == 0 || gate->engine_generation == 0 ||
        gate->excluded_channel_identity == 0) return 0;
    uint32_t frames = blocks[0].frames;
    uint64_t sequence = blocks[0].sequence;
    if (frames == 0 || frames > 1024 || sequence == 0 ||
        output_samples < (size_t)frames * 2) return 0;
    unsigned excluded = 0;
    for (unsigned c = 0; c < 4; ++c) {
        const struct prime_link_channel_block *b = &blocks[c];
        if (b->engine_generation != gate->engine_generation ||
            b->channel_identity == 0 || b->sequence != sequence ||
            b->frames != frames || b->left == 0 || b->right == 0) return 0;
        for (unsigned other = 0; other < c; ++other)
            if (blocks[other].channel_identity == b->channel_identity) return 0;
        if (b->channel_identity == gate->excluded_channel_identity) ++excluded;
    }
    if (excluded != 1) return 0;
    for (uint32_t i = 0; i < frames; ++i)
        for (unsigned c = 0; c < 4; ++c)
            if (!isfinite(blocks[c].left[i]) || !isfinite(blocks[c].right[i]))
                return 0;
    for (uint32_t i = 0; i < frames; ++i) {
        double left = 0, right = 0;
        for (unsigned c = 0; c < 4; ++c) {
            if (blocks[c].channel_identity == gate->excluded_channel_identity) continue;
            left += blocks[c].left[i];
            right += blocks[c].right[i];
        }
        output[i * 2] = s32(left);
        output[i * 2 + 1] = s32(right);
    }
    return 1;
}
