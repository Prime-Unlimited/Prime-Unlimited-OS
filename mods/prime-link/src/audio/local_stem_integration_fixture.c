#define _GNU_SOURCE
#include "deck_render_observer.h"

#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

/* A root-run synthetic Engine observer for the isolated producer/meter test.
 * It never opens the actual Engine object or an ALSA device. */
int main(void) {
    static const char path[] = "/dev/shm/prime-link-deck-fixture";
    int fd = open(path, O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC | O_NOFOLLOW, 0600);
    if (fd < 0) return 2;
    if (ftruncate(fd, sizeof(struct observer_record)) != 0) {
        close(fd); unlink(path); return 3;
    }
    struct observer_record *r = mmap(NULL, sizeof(*r), PROT_READ | PROT_WRITE,
                                      MAP_SHARED, fd, 0);
    close(fd);
    if (r == MAP_FAILED) { unlink(path); return 4; }
    memset(r, 0, sizeof(*r));
    memcpy(r->magic, "PLD1", 4);
    r->version = 5;
    r->engine_generation = 42;
    for (unsigned c = 0; c < 4; ++c)
        atomic_store(&r->instances[c], 11 + c);
    for (uint64_t call = 2; call < 165; ++call) {
        for (unsigned c = 0; c < 4; ++c) {
            struct observer_pcm_block *slot = &r->pcm[c][call % PRIME_LINK_PCM_BLOCKS];
            atomic_store_explicit(&slot->stamp, call * 2 - 1, memory_order_release);
            slot->call = call;
            slot->frames = PRIME_LINK_PCM_FRAMES;
            float value = c == 3 ? 0.4f : (c == 0 && call >= 75 ? 0.2f : 0.0f);
            for (unsigned i = 0; i < PRIME_LINK_PCM_FRAMES; ++i)
                slot->left[i] = slot->right[i] = value;
            atomic_store_explicit(&slot->stamp, call * 2, memory_order_release);
            atomic_store_explicit(&r->instance_calls[c], call + 1,
                                  memory_order_release);
        }
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 20000000};
        nanosleep(&delay, NULL);
    }
    munmap(r, sizeof(*r));
    unlink(path);
    return 0;
}
