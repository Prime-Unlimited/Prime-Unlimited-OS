#define _GNU_SOURCE
#include "deck_render_observer.h"

#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

/* Isolated test writer. It never loads Engine or an audio device. */
int main(int argc, char **argv) {
    if (argc != 2 || geteuid() != 0) return 2;
    int fd = open(argv[1], O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC | O_NOFOLLOW, 0600);
    if (fd < 0) return 3;
    if (ftruncate(fd, sizeof(struct observer_record)) != 0) {
        close(fd);
        unlink(argv[1]);
        return 3;
    }
    struct observer_record *r = mmap(NULL, sizeof(*r), PROT_READ | PROT_WRITE,
                                      MAP_SHARED, fd, 0);
    close(fd);
    if (r == MAP_FAILED) {
        unlink(argv[1]);
        return 3;
    }
    memset(r, 0, sizeof(*r));
    memcpy(r->magic, "PLD1", 4);
    r->version = 5;
    r->engine_generation = 42;
    struct timespec delay = {.tv_sec = 0, .tv_nsec = 5000000};
    for (uint64_t call = 1; call <= 180; ++call) {
        for (unsigned instance = 0; instance < PRIME_LINK_PCM_CHANNELS; ++instance) {
            atomic_store_explicit(&r->instance_calls[instance], call,
                                  memory_order_release);
            struct observer_pcm_block *block =
                &r->pcm[instance][call % PRIME_LINK_PCM_BLOCKS];
            atomic_store_explicit(&block->stamp, call * 2 - 1,
                                  memory_order_release);
            block->call = call;
            block->frames = PRIME_LINK_PCM_FRAMES;
            memset(block->left, 0, sizeof(block->left));
            memset(block->right, 0, sizeof(block->right));
            if (instance == 2) {
                block->left[0] = call == 50 ? 1.25f : 0.2f;
                block->right[0] = call == 50 ? -1.5f : -0.2f;
            }
            atomic_store_explicit(&block->stamp, call * 2,
                                  memory_order_release);
        }
        nanosleep(&delay, NULL);
    }
    munmap(r, sizeof(*r));
    return 0;
}
