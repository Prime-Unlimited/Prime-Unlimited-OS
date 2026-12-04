#include "observer_stem.h"

#include <errno.h>
#include <fcntl.h>
#include <inttypes.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

static int parse_u64(const char *text, uint64_t *value) {
    if (text[0] == '-') return 0;
    char *end = 0;
    errno = 0;
    unsigned long long parsed = strtoull(text, &end, 0);
    if (errno != 0 || end == text || *end != '\0' || parsed == 0) return 0;
    *value = (uint64_t)parsed;
    return 1;
}

int main(int argc, char **argv) {
    if (argc != 4) return 2;
    struct prime_link_stem_gate gate = {0};
    if (!parse_u64(argv[2], &gate.engine_generation) ||
        !parse_u64(argv[3], &gate.excluded_channel_identity)) return 2;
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
    if (r == MAP_FAILED || memcmp(r->magic, "PLD1", 4) != 0 || r->version != 5 ||
        r->engine_generation != gate.engine_generation) return 5;
    uint32_t highest = 0;
    uint64_t last_sequence = 0;
    unsigned valid = 0;
    for (unsigned attempt = 0; attempt < 20 && valid < 6; ++attempt) {
        int32_t output[PRIME_LINK_PCM_FRAMES * 2];
        uint64_t sequence = 0;
        if (prime_link_observer_local_stem(r, &gate, output, &sequence) &&
            sequence > last_sequence) {
            last_sequence = sequence;
            ++valid;
            for (unsigned i = 0; i < PRIME_LINK_PCM_FRAMES * 2; ++i) {
                int64_t sample = output[i];
                uint64_t magnitude = (uint64_t)(sample < 0 ? -sample : sample);
                uint32_t ppm = (uint32_t)(magnitude * 1000000u / (uint64_t)INT32_MAX);
                if (ppm > highest) highest = ppm;
            }
        }
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 50000000};
        nanosleep(&delay, 0);
    }
    munmap((void *)r, sizeof(*r));
    if (valid < 6) return 6;
    printf("local_stem_blocks=%u last_sequence=%" PRIu64 " peak_ppm=%u\n",
           valid, last_sequence, highest);
    return 0;
}
