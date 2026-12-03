#include "deck_render_observer.h"

#include <fcntl.h>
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
    const struct observer_record *r = mmap(NULL, sizeof(*r), PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (r == MAP_FAILED || memcmp(r->magic, "PLD1", 4) != 0 || r->version != 5)
        return 5;
    printf("generation=%llu calls=%llu channels=%u frames=%u\n",
           (unsigned long long)r->engine_generation,
           (unsigned long long)atomic_load(&r->calls),
           atomic_load(&r->last_channels), atomic_load(&r->last_frames));
    for (unsigned i = 0; i < 16; ++i) {
        unsigned long long identity = (unsigned long long)atomic_load(&r->instances[i]);
        if (identity != 0)
            printf("instance=%u address=0x%llx calls=%llu peak_ppm=%u sources=%u first_source_vtable=0x%llx source_type_hash=0x%llx\n", i + 1, identity,
                   (unsigned long long)atomic_load(&r->instance_calls[i]),
                   atomic_load(&r->peak_ppm[i]), atomic_load(&r->source_count[i]),
                   (unsigned long long)atomic_load(&r->source_vtable[i]),
                   (unsigned long long)atomic_load(&r->source_type_hash[i]));
    }
    munmap((void *)r, sizeof(*r));
    return 0;
}
