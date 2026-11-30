#include "input_tap.h"

#include <fcntl.h>
#include <inttypes.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

int main(int argc, char **argv) {
    const char *path = argc == 2 ? argv[1] : NULL;
    size_t bytes = sizeof(struct prime_link_input_header) +
                   (size_t)PRIME_LINK_INPUT_FRAMES * PRIME_LINK_INPUT_FRAME_BYTES;
    int fd;
    const unsigned char *mapping;
    const struct prime_link_input_header *header;
    uint64_t cursor, end, samples_seen = 0;
    double squares[PRIME_LINK_INPUT_CHANNELS] = {0};
    double peaks[PRIME_LINK_INPUT_CHANNELS] = {0};
    struct timespec delay = {0, 10000000};
    if (path == NULL || strncmp(path, "/dev/shm/prime-link-input-", 26) != 0) return 2;
    fd = open(path, O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    if (fd < 0) return 3;
    mapping = mmap(NULL, bytes, PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) return 4;
    header = (const struct prime_link_input_header *)mapping;
    if (memcmp(header->magic, PRIME_LINK_INPUT_MAGIC, 4) != 0 || header->abi != 1 ||
        header->channels != PRIME_LINK_INPUT_CHANNELS || header->rate != PRIME_LINK_INPUT_RATE ||
        header->capacity != PRIME_LINK_INPUT_FRAMES) return 5;
    cursor = atomic_load_explicit(&header->write_seq, memory_order_acquire);
    for (unsigned tick = 0; tick < 200; ++tick) {
        nanosleep(&delay, NULL);
        uint64_t before = atomic_load_explicit(&header->write_guard, memory_order_acquire);
        if (before & 1u) continue;
        end = atomic_load_explicit(&header->write_seq, memory_order_acquire);
        if (end < cursor) return 6;
        if (end - cursor > PRIME_LINK_INPUT_FRAMES) cursor = end - PRIME_LINK_INPUT_FRAMES;
        uint64_t count = end - cursor;
        if (count > 1024) count = 1024;
        double local_squares[PRIME_LINK_INPUT_CHANNELS] = {0};
        double local_peaks[PRIME_LINK_INPUT_CHANNELS] = {0};
        for (uint64_t frame = 0; frame < count; ++frame) {
            uint64_t index = (cursor + frame) & (PRIME_LINK_INPUT_FRAMES - 1u);
            const int32_t *pcm = (const int32_t *)(mapping + sizeof(*header) + index * PRIME_LINK_INPUT_FRAME_BYTES);
            for (unsigned channel = 0; channel < PRIME_LINK_INPUT_CHANNELS; ++channel) {
                double value = (double)pcm[channel] / 2147483648.0;
                double magnitude = fabs(value);
                local_squares[channel] += value * value;
                if (magnitude > local_peaks[channel]) local_peaks[channel] = magnitude;
            }
        }
        if (atomic_load_explicit(&header->write_guard, memory_order_acquire) != before) continue;
        cursor += count;
        samples_seen += count;
        for (unsigned channel = 0; channel < PRIME_LINK_INPUT_CHANNELS; ++channel) {
            squares[channel] += local_squares[channel];
            if (local_peaks[channel] > peaks[channel]) peaks[channel] = local_peaks[channel];
        }
    }
    printf("frames=%" PRIu64 " drops=%" PRIu64 "\n", samples_seen,
           atomic_load_explicit(&header->drops, memory_order_acquire));
    for (unsigned channel = 0; channel < PRIME_LINK_INPUT_CHANNELS; ++channel) {
        printf("channel %u rms=%.6f peak=%.6f\n", channel + 1,
               samples_seen ? sqrt(squares[channel] / (double)samples_seen) : 0.0, peaks[channel]);
    }
    munmap((void *)mapping, bytes);
    return 0;
}
