#define _GNU_SOURCE
#include "remote_input_ring.h"

#include <dlfcn.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
struct _snd_pcm_hw_params { int format, access; unsigned channels, rate; };
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;

static int child(const char *name) {
    int (*hw_params)(snd_pcm_t *, snd_pcm_hw_params_t *) =
        dlsym(RTLD_DEFAULT, "snd_pcm_hw_params");
    snd_pcm_sframes_t (*readi)(snd_pcm_t *, void *, snd_pcm_uframes_t) =
        dlsym(RTLD_DEFAULT, "snd_pcm_readi");
    if (hw_params == NULL || readi == NULL) return 20;
    snd_pcm_t *pcm = (snd_pcm_t *)0x1234;
    snd_pcm_hw_params_t profile = {10, 3, 6, 44100};
    if (hw_params(pcm, &profile) != 0) return 21;
    int32_t data[256 * 6];
    if (readi(pcm, data, 256) != 256) return 22;
    for (unsigned frame = 0; frame < 256; ++frame) {
        if (data[frame * 6] != (int32_t)(1000 + frame * 6) ||
            data[frame * 6 + 4] != 123456 || data[frame * 6 + 5] != -234567)
            return 23;
    }
    for (unsigned i = 0; i < 3; ++i)
        if (readi(pcm, data, 256) != 256) return 24;
    if (readi(pcm, data, 256) != 256 || data[4] != 0 || data[5] != 0 ||
        data[0] != 1000) return 25; /* active but empty: remote pair silent */
    int fd = shm_open(name, O_RDWR | O_CLOEXEC, 0);
    if (fd < 0) return 26;
    struct prime_link_remote_ring *ring = mmap(NULL, sizeof(*ring),
                                                PROT_READ | PROT_WRITE,
                                                MAP_SHARED, fd, 0);
    close(fd);
    if (ring == MAP_FAILED) return 27;
    atomic_store(&ring->active, 0);
    if (readi(pcm, data, 256) != 256 || data[4] != 1004 || data[5] != 1005)
        return 28; /* inactive: original capture untouched */
    munmap(ring, sizeof(*ring));
    return 0;
}

int main(int argc, char **argv) {
    if (argc == 3 && strcmp(argv[1], "--child") == 0) return child(argv[2]);
    if (argc != 3 || geteuid() != 0) return 2;
    char name[80];
    snprintf(name, sizeof(name), "/prime-link-remote-test-%ld", (long)getpid());
    int fd = shm_open(name, O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC, 0600);
    if (fd < 0) return 3;
    if (ftruncate(fd, sizeof(struct prime_link_remote_ring)) != 0) return 4;
    struct prime_link_remote_ring *ring = mmap(NULL, sizeof(*ring),
                                                PROT_READ | PROT_WRITE,
                                                MAP_SHARED, fd, 0);
    close(fd);
    if (ring == MAP_FAILED) return 5;
    prime_link_remote_ring_init(ring);
    int32_t block[256 * 2];
    for (unsigned i = 0; i < 256; ++i) {
        block[i * 2] = 123456;
        block[i * 2 + 1] = -234567;
    }
    for (unsigned i = 0; i < 4; ++i)
        if (!prime_link_remote_ring_write(ring, block, 256)) return 6;
    atomic_store(&ring->active, 1);
    pid_t pid = fork();
    if (pid < 0) return 7;
    if (pid == 0) {
        char preload[1024];
        if (snprintf(preload, sizeof(preload), "%s:%s", argv[1], argv[2]) >=
            (int)sizeof(preload)) _exit(8);
        setenv("LD_PRELOAD", preload, 1);
        setenv("PRIME_LINK_REMOTE_SHM", name, 1);
        setenv("PRIME_LINK_TAP_TEST", "1", 1);
        execl(argv[0], argv[0], "--child", name, (char *)0);
        _exit(9);
    }
    int status = 0;
    int ok = waitpid(pid, &status, 0) == pid && WIFEXITED(status) &&
             WEXITSTATUS(status) == 0;
    munmap(ring, sizeof(*ring));
    shm_unlink(name);
    if (!ok) {
        fprintf(stderr, "remote-input-hook-test: child status %d\n", status);
        return 10;
    }
    puts("remote-input-hook-test: ok");
    return 0;
}
