#define _GNU_SOURCE
#include "local_stem_producer.h"

#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#ifndef PRIME_LINK_STEM_PRODUCER_NO_MAIN
static volatile sig_atomic_t stopping;
static const char output_path[] = "/dev/shm/prime-link-local-stem";
static const char observer_prefix[] = "/dev/shm/prime-link-deck-";

static void stop_requested(int signal_number) {
    (void)signal_number;
    stopping = 1;
}

static int parse_ppm(const char *text, uint32_t *value) {
    if (text == NULL || *text == '\0' || *text == '-') return 0;
    char *end = NULL;
    errno = 0;
    unsigned long parsed = strtoul(text, &end, 10);
    if (errno != 0 || *end != '\0' || parsed > 1000000ul) return 0;
    *value = (uint32_t)parsed;
    return 1;
}
#endif

/* A repeated observation is normal between 256-frame callbacks. A missed
 * callback is fatal because the network source requires continuous PCM. */
int prime_link_stem_producer_step(struct prime_link_stem_ring *ring,
                                  const struct observer_record *observer,
                                  const struct prime_link_stem_gate *gate) {
    if (ring == NULL || observer == NULL || gate == NULL ||
        memcmp(observer->magic, "PLD1", 4) != 0 || observer->version != 5 ||
        observer->engine_generation != gate->engine_generation ||
        atomic_load_explicit(&ring->faulted, memory_order_acquire)) {
        prime_link_stem_ring_deactivate(ring);
        return -1;
    }
    uint64_t newest = UINT64_MAX;
    uint64_t oldest = 0;
    for (unsigned i = 0; i < PRIME_LINK_PCM_CHANNELS; ++i) {
        uint64_t calls = atomic_load_explicit(&observer->instance_calls[i],
                                               memory_order_acquire);
        if (calls < 2) return 0;
        if (calls < newest) newest = calls;
        if (calls > oldest) oldest = calls;
    }
    if (oldest - newest > 1) {
        prime_link_stem_ring_deactivate(ring);
        return -1;
    }
    uint64_t target = newest - 1;
    uint64_t previous = atomic_load_explicit(&ring->block_seq, memory_order_acquire);
    if (target == previous) return 0;
    if (previous != 0 && (target < previous ||
        target - previous >= PRIME_LINK_PCM_BLOCKS)) {
        prime_link_stem_ring_deactivate(ring);
        return -1;
    }
    uint64_t first = previous == 0 ? target : previous + 1;
    for (uint64_t call = first; call <= target; ++call) {
        if (!prime_link_stem_ring_publish_at(ring, observer, gate, call)) return -1;
    }
    return 1;
}

#ifndef PRIME_LINK_STEM_PRODUCER_NO_MAIN
int main(int argc, char **argv) {
    if (argc != 11 || geteuid() != 0) return 2;
    if (strcmp(argv[2], output_path) != 0 ||
        strncmp(argv[1], observer_prefix, strlen(observer_prefix)) != 0 ||
        argv[1][strlen(observer_prefix)] == '\0' ||
        strchr(argv[1] + strlen(observer_prefix), '/') != NULL) return 2;
    uint32_t off[4], on[4];
    for (unsigned i = 0; i < 4; ++i)
        if (!parse_ppm(argv[3 + i], &off[i]) ||
            !parse_ppm(argv[7 + i], &on[i])) return 2;
    int observer_fd = open(argv[1], O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    if (observer_fd < 0) return 3;
    struct stat status;
    if (fstat(observer_fd, &status) != 0 || !S_ISREG(status.st_mode) ||
        status.st_uid != 0 || (status.st_mode & 0777) != 0600 ||
        status.st_size != sizeof(struct observer_record)) {
        close(observer_fd);
        return 3;
    }
    const struct observer_record *observer = mmap(NULL, sizeof(*observer),
                                                   PROT_READ, MAP_SHARED, observer_fd, 0);
    close(observer_fd);
    if (observer == MAP_FAILED) return 3;
    struct prime_link_stem_gate gate;
    if (!prime_link_observer_gate_from_pilot(observer, off, on, &gate)) {
        munmap((void *)observer, sizeof(*observer));
        return 4;
    }
    int ring_fd = open(argv[2], O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC | O_NOFOLLOW, 0600);
    if (ring_fd < 0) {
        munmap((void *)observer, sizeof(*observer));
        return 5;
    }
    if (ftruncate(ring_fd, sizeof(struct prime_link_stem_ring)) != 0) {
        close(ring_fd); unlink(argv[2]); munmap((void *)observer, sizeof(*observer));
        return 5;
    }
    struct prime_link_stem_ring *ring = mmap(NULL, sizeof(*ring),
                                             PROT_READ | PROT_WRITE, MAP_SHARED, ring_fd, 0);
    close(ring_fd);
    if (ring == MAP_FAILED) {
        unlink(argv[2]); munmap((void *)observer, sizeof(*observer));
        return 5;
    }
    prime_link_stem_ring_init(ring);
    struct sigaction action = {.sa_handler = stop_requested};
    sigemptyset(&action.sa_mask);
    sigaction(SIGTERM, &action, NULL);
    sigaction(SIGINT, &action, NULL);
    int result = 0;
    struct timespec last_advance;
    if (clock_gettime(CLOCK_MONOTONIC, &last_advance) != 0) result = 6;
    while (!stopping && result == 0) {
        int step = prime_link_stem_producer_step(ring, observer, &gate);
        if (step < 0) { result = 6; break; }
        struct timespec now;
        if (clock_gettime(CLOCK_MONOTONIC, &now) != 0) { result = 6; break; }
        if (step > 0) last_advance = now;
        if ((now.tv_sec - last_advance.tv_sec) * 1000000000L +
            (now.tv_nsec - last_advance.tv_nsec) > 250000000L) {
            result = 7;
            break;
        }
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 1000000};
        nanosleep(&delay, NULL);
    }
    prime_link_stem_ring_deactivate(ring);
    munmap(ring, sizeof(*ring));
    munmap((void *)observer, sizeof(*observer));
    unlink(argv[2]);
    return result;
}
#endif
