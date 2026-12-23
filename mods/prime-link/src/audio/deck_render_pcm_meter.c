#include "deck_render_observer.h"

#include <fcntl.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

static int measure_window(const struct observer_record *r) {
    uint64_t previous[PRIME_LINK_PCM_CHANNELS];
    uint32_t reads[PRIME_LINK_PCM_CHANNELS] = {0};
    uint64_t fullscale[PRIME_LINK_PCM_CHANNELS] = {0};
    uint64_t nonfinite[PRIME_LINK_PCM_CHANNELS] = {0};
    double peak[PRIME_LINK_PCM_CHANNELS] = {0};
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        uint64_t calls = atomic_load_explicit(&r->instance_calls[i], memory_order_acquire);
        previous[i] = calls > 1 ? calls - 1 : 0;
    }
    for (unsigned attempt = 0; attempt < 100; ++attempt) {
        for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
            uint64_t calls = atomic_load_explicit(&r->instance_calls[i], memory_order_acquire);
            if (calls < 2) continue;
            uint64_t target = calls - 1;
            if (previous[i] == 0) { previous[i] = target; continue; }
            if (target < previous[i] || target - previous[i] >= PRIME_LINK_PCM_BLOCKS)
                return 6;
            for (uint64_t call = previous[i] + 1; call <= target; ++call) {
                struct observer_pcm_copy block;
                if (!prime_link_observer_pcm_copy(r, i, call, &block)) return 6;
                for (unsigned frame = 0; frame < block.frames; ++frame) {
                    float samples[2] = {block.left[frame], block.right[frame]};
                    for (unsigned channel = 0; channel < 2; ++channel) {
                        double magnitude = fabs((double)samples[channel]);
                        if (!isfinite(magnitude)) { ++nonfinite[i]; continue; }
                        if (magnitude > peak[i]) peak[i] = magnitude;
                        if (magnitude >= 1.0) ++fullscale[i];
                    }
                }
                ++reads[i];
            }
            previous[i] = target;
        }
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 10000000};
        nanosleep(&delay, NULL);
    }
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        double ppm = peak[i] * 1000000.0;
        uint32_t raw_peak = ppm >= (double)UINT32_MAX ? UINT32_MAX : (uint32_t)ppm;
        printf("instance=%u window_reads=%u raw_peak_ppm=%u fullscale_samples=%llu nonfinite_samples=%llu\n",
               i + 1, reads[i], raw_peak,
               (unsigned long long)fullscale[i], (unsigned long long)nonfinite[i]);
    }
    return 0;
}

int main(int argc, char **argv) {
    if (argc != 2 && !(argc == 3 && strcmp(argv[2], "--window") == 0)) return 2;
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
    if (r == MAP_FAILED || memcmp(r->magic, "PLD1", 4) != 0 || r->version != 5)
        return 5;
    if (argc == 3) {
        int result = measure_window(r);
        munmap((void *)r, sizeof(*r));
        return result;
    }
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
        uint32_t fullscale_samples = 0;
        for (unsigned f = 0; f < block.frames; ++f) {
            float left = fabsf(block.left[f]);
            float right = fabsf(block.right[f]);
            if (!isfinite(left) || !isfinite(right)) {
                peak = NAN;
                break;
            }
            if (left > peak) peak = left;
            if (right > peak) peak = right;
            if (left >= 1.0f) ++fullscale_samples;
            if (right >= 1.0f) ++fullscale_samples;
        }
        double raw_ppm = (double)peak * 1000000.0;
        uint32_t raw_peak_ppm = isfinite(peak) ?
            (raw_ppm >= (double)UINT32_MAX ? UINT32_MAX : (uint32_t)raw_ppm) : 0u;
        printf("instance=%u pcm=ready call=%llu frames=%u peak_ppm=%u raw_peak_ppm=%u fullscale_samples=%u\n",
               i + 1, (unsigned long long)block.call, block.frames,
               isfinite(peak) ? (unsigned)(fminf(peak, 1.0f) * 1000000.0f) : 0u,
               raw_peak_ppm, fullscale_samples);
    }
    munmap((void *)r, sizeof(*r));
    return 0;
}
