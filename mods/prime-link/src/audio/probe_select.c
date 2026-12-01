#define _GNU_SOURCE
#include "input_probe.h"

#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

int main(int argc, char **argv) {
    int fd;
    struct stat info;
    struct prime_link_probe_control *control;
    char *end;
    unsigned long pair;
    if (argc != 3 || strncmp(argv[1], "/dev/shm/prime-link-probe-", 26) != 0) return 2;
    pair = strtoul(argv[2], &end, 10);
    if (*end != '\0' || pair > 3) return 2;
    fd = open(argv[1], O_RDWR | O_CLOEXEC | O_NOFOLLOW);
    if (fd < 0) return 3;
    if (fstat(fd, &info) != 0 || !S_ISREG(info.st_mode) || info.st_size != (off_t)sizeof(*control) ||
        (info.st_mode & 0777) != 0600 || info.st_uid != geteuid()) { close(fd); return 4; }
    control = mmap(NULL, sizeof(*control), PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    close(fd);
    if (control == MAP_FAILED) return 5;
    if (memcmp(control->magic, "PLP1", 4) != 0 || control->version != 1) return 6;
    atomic_store_explicit(&control->pair, (uint32_t)pair, memory_order_release);
    printf("probe pair %lu\n", pair);
    munmap(control, sizeof(*control));
    return 0;
}
