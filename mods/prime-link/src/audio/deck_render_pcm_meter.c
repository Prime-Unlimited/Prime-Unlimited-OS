#include "deck_render_observer.h"

#include <fcntl.h>
#include <math.h>
#include <stdio.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    int fd = open(argv[1], O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    if (fd < 0) return 3;
    struct stat status;
    if (fstat(fd, &status) != 0 || !S_ISREG(status.st_mode) ||
        status.st_size != sizeof(struct observer_record) || status.st_uid != geteuid()) {
        close(fd);
        return 4;
    }
    const struct observer_record *r = mmap(NULL, sizeof(*r), PROT_READ,
                                           MAP_SHARED, fd, 0);
    close(fd);
    if (r == MAP_FAILED || memcmp(r->magic, "PLD1", 4) != 0 || r->version != 4)
        return 5;
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        uint64_t latest = atomic_load_explicit(&r->instance_calls[i], memory_order_acquire);
        struct observer_pcm_copy block;
        int ready = prime_link_observer_pcm_copy(r, i, latest, &block);
        if (!ready && latest > 1)
            ready = prime_link_observer_pcm_copy(r, i, latest - 1, &block);
        if (!ready) {
            printf("instance=%u pcm=unavailable calls=%llu\n", i + 1,
                   (unsigned long long)latest);
            continue;
        }
        float peak = 0;
        for (unsigned f = 0; f < block.frames; ++f) {
            float left = fabsf(block.left[f]);
            float right = fabsf(block.right[f]);
            if (!isfinite(left) || !isfinite(right)) {
                peak = NAN;
                break;
            }
            if (left > peak) peak = left;
            if (right > peak) peak = right;
        }
        printf("instance=%u pcm=ready call=%llu frames=%u peak_ppm=%u\n",
               i + 1, (unsigned long long)block.call, block.frames,
               isfinite(peak) ? (unsigned)(fminf(peak, 1.0f) * 1000000.0f) : 0u);
    }
    munmap((void *)r, sizeof(*r));
    return 0;
}
