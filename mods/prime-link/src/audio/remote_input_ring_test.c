#include "remote_input_ring.h"

#include <stdio.h>
#include <stdlib.h>

int main(void) {
    struct prime_link_remote_ring *ring = malloc(sizeof(*ring));
    if (ring == 0) return 1;
    prime_link_remote_ring_init(ring);
    struct prime_link_remote_reader reader = {0};
    int32_t source[256 * 2], output[256 * 2];
    for (unsigned i = 0; i < 256 * 2; ++i) source[i] = 1000 + (int32_t)i;
    if (prime_link_remote_ring_read(ring, &reader, output, 256) || output[0] != 0)
        return 2;
    for (unsigned i = 0; i < 4; ++i)
        if (!prime_link_remote_ring_write(ring, source, 256)) return 3;
    atomic_store(&ring->active, 1);
    if (!prime_link_remote_ring_read(ring, &reader, output, 256) ||
        output[0] != 1000 || output[1] != 1001) return 4;
    for (unsigned i = 0; i < 3; ++i)
        if (!prime_link_remote_ring_read(ring, &reader, output, 256)) return 5;
    if (prime_link_remote_ring_read(ring, &reader, output, 256) || output[0] != 0)
        return 6;
    for (unsigned i = 0; i < 3; ++i)
        if (!prime_link_remote_ring_write(ring, source, 256)) return 7;
    if (prime_link_remote_ring_read(ring, &reader, output, 256)) return 8;
    if (!prime_link_remote_ring_write(ring, source, 256) ||
        !prime_link_remote_ring_read(ring, &reader, output, 256) ||
        output[0] != 1000) return 9;
    atomic_store(&ring->active, 0);
    if (prime_link_remote_ring_read(ring, &reader, output, 256) || output[0] != 0)
        return 10;
    atomic_store(&ring->active, 1);
    if (prime_link_remote_ring_read(ring, &reader, output, 256)) return 11;
    for (unsigned i = 0; i < 70; ++i)
        if (!prime_link_remote_ring_write(ring, source, 256)) return 12;
    if (prime_link_remote_ring_read(ring, &reader, output, 256) || output[0] != 0)
        return 13; /* overrun must not replay overwritten audio */
    for (unsigned i = 0; i < 4; ++i)
        if (!prime_link_remote_ring_write(ring, source, 256)) return 14;
    if (!prime_link_remote_ring_read(ring, &reader, output, 256) || output[0] != 1000)
        return 15;
    free(ring);
    puts("remote-input-ring-test: ok");
    return 0;
}
