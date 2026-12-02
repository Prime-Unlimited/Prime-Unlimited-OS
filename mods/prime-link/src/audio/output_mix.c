#include "output_mix.h"

#include <limits.h>
#include <string.h>

static int32_t saturate_s32(int64_t value) {
    if (value > INT32_MAX) return INT32_MAX;
    if (value < INT32_MIN) return INT32_MIN;
    return (int32_t)value;
}

int prime_link_mix_remote_output(int32_t *destination, size_t destination_samples,
                                 const int32_t *local, size_t local_samples,
                                 const int32_t *remote_stereo, size_t remote_samples,
                                 size_t frames, unsigned left, unsigned right,
                                 uint16_t gain_q15) {
    size_t frame;
    if (destination == NULL || local == NULL || remote_stereo == NULL ||
        frames == 0 || frames > 1024 || left >= 8 || right >= 8 || left == right ||
        gain_q15 > 32768 || destination == local ||
        destination_samples < frames * 8 || local_samples < frames * 8 ||
        remote_samples < frames * 2) return 0;
    memcpy(destination, local, frames * 8 * sizeof(int32_t));
    for (frame = 0; frame < frames; ++frame) {
        size_t local_base = frame * 8;
        size_t remote_base = frame * 2;
        int64_t add_left = ((int64_t)remote_stereo[remote_base] * gain_q15) / 32768;
        int64_t add_right = ((int64_t)remote_stereo[remote_base + 1] * gain_q15) / 32768;
        destination[local_base + left] = saturate_s32((int64_t)destination[local_base + left] + add_left);
        destination[local_base + right] = saturate_s32((int64_t)destination[local_base + right] + add_right);
    }
    return 1;
}
