#include "output_mix.h"

#include <limits.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

static int fail(const char *what) { fprintf(stderr, "output-mix-test: %s\n", what); return 1; }

int main(void) {
    int32_t local[16] = {1000, -1000, 3, 4, 5, 6, 7, 8,
                         INT32_MAX-1, INT32_MIN+1, 13, 14, 15, 16, 17, 18};
    int32_t original[16];
    int32_t remote[4] = {2000, -2000, 2000, -2000};
    int32_t output[16];
    memcpy(original, local, sizeof local);
    memset(output, 0x5a, sizeof output);
    if (!prime_link_mix_remote_output(output, 16, local, 16, remote, 4, 2, 0, 1, 16384))
        return fail("valid block rejected");
    if (output[0] != 2000 || output[1] != -2000 || output[8] != INT32_MAX ||
        output[9] != INT32_MIN || output[2] != 3 || output[15] != 18)
        return fail("wrong mix, saturation, or channel isolation");
    if (memcmp(original, local, sizeof local) != 0) return fail("source changed");
    memset(output, 0x5a, sizeof output);
    if (prime_link_mix_remote_output(output, 16, local, 16, remote, 4, 2, 0, 0, 16384))
        return fail("invalid channel pair accepted");
    for (unsigned i = 0; i < 16; ++i) if (output[i] != 0x5a5a5a5a)
        return fail("destination changed after rejection");
    puts("output-mix-test: ok");
    return 0;
}
