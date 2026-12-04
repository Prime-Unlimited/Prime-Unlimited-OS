#define _GNU_SOURCE
#include "remote_input_ring.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;

static snd_pcm_sframes_t (*real_readi)(snd_pcm_t *, void *, snd_pcm_uframes_t);
static int (*real_hw_params)(snd_pcm_t *, snd_pcm_hw_params_t *);
static int (*get_format)(const snd_pcm_hw_params_t *, int *);
static int (*get_access)(const snd_pcm_hw_params_t *, int *);
static int (*get_channels)(const snd_pcm_hw_params_t *, unsigned *);
static int (*get_rate)(const snd_pcm_hw_params_t *, unsigned *, int *);
static const struct prime_link_remote_ring *ring;
static struct prime_link_remote_reader reader;
static _Atomic uintptr_t matched_pcm;

static int target_engine(void) {
    char path[256];
    ssize_t length;
    const char *test = getenv("PRIME_LINK_TAP_TEST");
    if (test != NULL && strcmp(test, "1") == 0) return 1;
    length = readlink("/proc/self/exe", path, sizeof(path) - 1);
    if (length <= 0 || length >= (ssize_t)sizeof(path)) return 0;
    path[length] = '\0';
    if (strcmp(path, "/usr/Engine/Engine") != 0) return 0;
    static const unsigned char build_id[20] = {
        0x04, 0x03, 0x35, 0x91, 0x8d, 0xb1, 0x14, 0x4f, 0x0c, 0x34,
        0x52, 0xd6, 0xf2, 0x30, 0x88, 0xd3, 0xc3, 0xa9, 0x46, 0x13
    };
    unsigned char actual[20];
    struct stat status;
    int fd = open(path, O_RDONLY | O_CLOEXEC);
    if (fd < 0) return 0;
    int valid = fstat(fd, &status) == 0 && status.st_size == 49089864 &&
                pread(fd, actual, sizeof(actual), 0x2e0) == (ssize_t)sizeof(actual) &&
                memcmp(actual, build_id, sizeof(actual)) == 0;
    close(fd);
    return valid;
}

__attribute__((constructor)) static void remote_init(void) {
    real_readi = dlsym(RTLD_NEXT, "snd_pcm_readi");
    real_hw_params = dlsym(RTLD_NEXT, "snd_pcm_hw_params");
    get_format = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_format");
    get_access = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_access");
    get_channels = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_channels");
    get_rate = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_rate");
    if (!target_engine() || real_readi == NULL || real_hw_params == NULL ||
        get_format == NULL || get_access == NULL || get_channels == NULL ||
        get_rate == NULL) return;
    const char *name = getenv("PRIME_LINK_REMOTE_SHM");
    if (name == NULL || strncmp(name, "/prime-link-remote-", 19) != 0 ||
        strchr(name + 1, '/') != NULL || strlen(name) > 80) return;
    int fd = shm_open(name, O_RDONLY | O_CLOEXEC, 0);
    if (fd < 0) return;
    struct stat status;
    if (fstat(fd, &status) != 0 || !S_ISREG(status.st_mode) ||
        status.st_size != sizeof(*ring) || status.st_uid != 0 ||
        (status.st_mode & 0777) != 0600) {
        close(fd);
        return;
    }
    void *mapping = mmap(NULL, sizeof(*ring), PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) return;
    ring = mapping;
    if (memcmp(ring->magic, "PLR1", 4) != 0 || ring->version != 1 ||
        ring->rate != 44100 || ring->channels != 2 ||
        ring->capacity != PRIME_LINK_REMOTE_CAPACITY) {
        munmap(mapping, sizeof(*ring));
        ring = NULL;
    }
}

int snd_pcm_hw_params(snd_pcm_t *pcm, snd_pcm_hw_params_t *params) {
    if (real_hw_params == NULL) return -ENOSYS;
    int result = real_hw_params(pcm, params);
    if (result < 0 || ring == NULL || pcm == NULL || params == NULL) return result;
    int format = -1, access = -1, direction = 0;
    unsigned channels = 0, rate = 0;
    if (get_format(params, &format) == 0 && get_access(params, &access) == 0 &&
        get_channels(params, &channels) == 0 &&
        get_rate(params, &rate, &direction) == 0 && format == 10 &&
        access == 3 && channels == 6 && rate == 44100)
        atomic_store_explicit(&matched_pcm, (uintptr_t)pcm, memory_order_release);
    else if (atomic_load_explicit(&matched_pcm, memory_order_acquire) == (uintptr_t)pcm)
        atomic_store_explicit(&matched_pcm, 0, memory_order_release);
    return result;
}

snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    if (real_readi == NULL) return -ENOSYS;
    snd_pcm_sframes_t received = real_readi(pcm, buffer, frames);
    if (received <= 0 || buffer == NULL || ring == NULL ||
        (uint64_t)received > PRIME_LINK_REMOTE_MAX_BLOCK ||
        atomic_load_explicit(&matched_pcm, memory_order_acquire) != (uintptr_t)pcm)
        return received;
    int active = atomic_load_explicit(&ring->active, memory_order_acquire) == 1;
    int32_t remote[PRIME_LINK_REMOTE_MAX_BLOCK * 2u];
    (void)prime_link_remote_ring_read(ring, &reader, remote, (uint32_t)received);
    if (!active || atomic_load_explicit(&ring->active, memory_order_acquire) != 1)
        return received;
    int32_t *capture = buffer;
    for (snd_pcm_sframes_t frame = 0; frame < received; ++frame) {
        capture[(size_t)frame * 6u + 4u] = remote[(size_t)frame * 2u];
        capture[(size_t)frame * 6u + 5u] = remote[(size_t)frame * 2u + 1u];
    }
    return received;
}
