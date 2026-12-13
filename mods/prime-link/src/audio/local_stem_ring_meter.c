#define _GNU_SOURCE
#include "local_stem_ring.h"

#include <fcntl.h>
#include <inttypes.h>
#include <limits.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    int fd = open(argv[1], O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    if (fd < 0) return 3;
    struct stat status;
    if (fstat(fd, &status) != 0 || !S_ISREG(status.st_mode) ||
        status.st_uid != geteuid() || (status.st_mode & 0777) != 0600 ||
        status.st_size != sizeof(struct prime_link_stem_ring)) {
        close(fd);
        return 3;
    }
    const struct prime_link_stem_ring *ring = mmap(NULL, sizeof(*ring),
                                                   PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (ring == MAP_FAILED || memcmp(ring->magic, "PLS1", 4) != 0 ||
        ring->version != 1 || ring->channels != 2 || ring->rate != 44100 ||
        ring->frame_bytes != 8 || ring->capacity != PRIME_LINK_STEM_CAPACITY)
        return 4;
    uint64_t previous = atomic_load_explicit(&ring->write_seq, memory_order_acquire);
    uint64_t last = previous;
    unsigned blocks = 0;
    uint32_t highest = 0;
    uint32_t highest_rms = 0;
    for (unsigned attempt = 0; attempt < 100; ++attempt) {
        uint64_t guard = atomic_load_explicit(&ring->guard, memory_order_acquire);
        uint64_t now = atomic_load_explicit(&ring->write_seq, memory_order_acquire);
        if (!(guard & 1u) && now > previous && now - previous <= PRIME_LINK_STEM_CAPACITY &&
            atomic_load_explicit(&ring->active, memory_order_acquire) == 1 &&
            atomic_load_explicit(&ring->faulted, memory_order_acquire) == 0) {
            uint32_t peak = 0;
            double energy = 0.0;
            for (uint64_t frame = previous; frame < now; ++frame) {
                uint64_t index = (frame & (PRIME_LINK_STEM_CAPACITY - 1u)) * 2u;
                for (unsigned channel = 0; channel < 2; ++channel) {
                    int64_t sample = ring->pcm[index + channel];
                    uint64_t magnitude = (uint64_t)(sample < 0 ? -sample : sample);
                    uint32_t ppm = (uint32_t)(magnitude * 1000000u / (uint64_t)INT32_MAX);
                    if (ppm > peak) peak = ppm;
                    double normalized = (double)sample / (double)INT32_MAX;
                    energy += normalized * normalized;
                }
            }
            if (atomic_load_explicit(&ring->guard, memory_order_acquire) == guard) {
                uint32_t rms = (uint32_t)(sqrt(energy / (double)((now - previous) * 2u)) * 1000000.0);
                previous = now;
                last = now;
                blocks++;
                if (peak > highest) highest = peak;
                if (rms > highest_rms) highest_rms = rms;
            }
        }
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 10000000};
        nanosleep(&delay, NULL);
    }
    munmap((void *)ring, sizeof(*ring));
    if (blocks < 10) return 5;
    printf("local_stem_reads=%u last_frames=%" PRIu64 " peak_ppm=%u rms_ppm=%u\n",
           blocks, last, highest, highest_rms);
    return 0;
}
