#include "channel_calibration.h"

#include <stdint.h>
#include <stdio.h>

int main(void) {
    const uint32_t off[4] = {0, 0, 112, 0};
    const uint32_t on[4] = {0, 0, 23762, 0};
    const uint32_t ambiguous[4] = {0, 16000, 23762, 0};
    const uint32_t leak[4] = {0, 2000, 23762, 0};
    const uint32_t playing[4] = {0, 0, 3000, 0};
    if (prime_link_find_pilot_channel(off, on, 4) != 2 ||
        prime_link_find_pilot_channel(off, ambiguous, 4) != -1 ||
        prime_link_find_pilot_channel(off, leak, 4) != -1 ||
        prime_link_find_pilot_channel(playing, on, 4) != -1 ||
        prime_link_find_pilot_channel(off, off, 4) != -1 ||
        prime_link_find_pilot_channel(0, on, 4) != -1)
        return 1;
    puts("channel-calibration-test: ok");
    return 0;
}
