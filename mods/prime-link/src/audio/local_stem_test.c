#include "local_stem.h"

#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <math.h>

int main(void) {
    float local_a[2] = {0.25f, 0.25f};
    float local_b[2] = {0.125f, 0.125f};
    float remote[2] = {0.5f, 0.5f};
    float silent[2] = {0, 0};
    struct prime_link_channel_block blocks[4] = {
        {9, 11, 42, 2, local_a, local_a},
        {9, 12, 42, 2, local_b, local_b},
        {9, 14, 42, 2, remote, remote},
        {9, 13, 42, 2, silent, silent},
    };
    struct prime_link_stem_gate gate = {9, 14};
    int32_t out[4];
    if (!prime_link_make_local_stem(out, 4, blocks, &gate) ||
        out[0] != 805306368 || out[1] != 805306368) return 1;
    blocks[1].sequence = 41;
    if (prime_link_make_local_stem(out, 4, blocks, &gate) || out[0] != 0) return 2;
    blocks[1].sequence = 42;
    blocks[2].engine_generation = 10;
    if (prime_link_make_local_stem(out, 4, blocks, &gate) || out[0] != 0) return 3;
    blocks[2].engine_generation = 9;
    gate.excluded_channel_identity = 99;
    if (prime_link_make_local_stem(out, 4, blocks, &gate) || out[0] != 0) return 4;
    gate.excluded_channel_identity = 14;
    remote[0] = NAN;
    if (prime_link_make_local_stem(out, 4, blocks, &gate) || out[0] != 0) return 5;
    puts("local-stem-test: ok");
    return 0;
}
