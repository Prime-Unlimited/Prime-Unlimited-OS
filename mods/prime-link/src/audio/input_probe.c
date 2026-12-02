#define _GNU_SOURCE
#include "input_probe.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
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
static struct prime_link_probe_control *control;
static _Atomic uintptr_t matched_pcm;
static _Atomic uint32_t phase;

static int is_engine(void) {
    char path[256];
    ssize_t length;
    const char *test = getenv("PRIME_LINK_TAP_TEST");
    if (test != NULL && strcmp(test, "1") == 0) return 1;
    length = readlink("/proc/self/exe", path, sizeof(path) - 1);
    if (length <= 0 || length >= (ssize_t)sizeof(path)) return 0;
    path[length] = '\0';
    return strcmp(path, "/usr/Engine/Engine") == 0;
}

__attribute__((constructor)) static void probe_init(void) {
    const char *name;
    int fd;
    void *mapping;
    real_readi = dlsym(RTLD_NEXT, "snd_pcm_readi");
    real_hw_params = dlsym(RTLD_NEXT, "snd_pcm_hw_params");
    get_format = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_format");
    get_access = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_access");
    get_channels = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_channels");
    get_rate = dlsym(RTLD_NEXT, "snd_pcm_hw_params_get_rate");
    if (!is_engine() || real_readi == NULL || real_hw_params == NULL ||
        get_format == NULL || get_access == NULL || get_channels == NULL || get_rate == NULL) return;
    name = getenv("PRIME_LINK_PROBE_SHM");
    if (name == NULL || strncmp(name, "/prime-link-probe-", 18) != 0 ||
        strchr(name + 1, '/') != NULL || strlen(name) > 80) return;
    fd = shm_open(name, O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC, 0600);
    if (fd < 0) return;
    if (ftruncate(fd, sizeof(*control)) != 0) { close(fd); shm_unlink(name); return; }
    mapping = mmap(NULL, sizeof(*control), PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) { shm_unlink(name); return; }
    control = mapping;
    memset(mapping, 0, sizeof(*control));
    memcpy(control->magic, "PLP1", 4);
    control->version = 1;
}

int snd_pcm_hw_params(snd_pcm_t *pcm, snd_pcm_hw_params_t *params) {
    int result;
    int format = -1, access = -1, direction = 0;
    unsigned channels = 0, rate = 0;
    if (real_hw_params == NULL) return -ENOSYS;
    result = real_hw_params(pcm, params);
    if (result < 0 || control == NULL || pcm == NULL || params == NULL) return result;
    if (get_format(params, &format) == 0 && get_access(params, &access) == 0 &&
        get_channels(params, &channels) == 0 && get_rate(params, &rate, &direction) == 0 &&
        format == 10 && access == 3 && channels == 6 && rate == 44100) {
        atomic_store_explicit(&matched_pcm, (uintptr_t)pcm, memory_order_release);
    } else if (atomic_load_explicit(&matched_pcm, memory_order_acquire) == (uintptr_t)pcm) {
        atomic_store_explicit(&matched_pcm, 0, memory_order_release);
    }
    return result;
}

static int32_t clamp_s32(int64_t value) {
    if (value > INT32_MAX) return INT32_MAX;
    if (value < INT32_MIN) return INT32_MIN;
    return (int32_t)value;
}

snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    snd_pcm_sframes_t received;
    uint32_t pair;
    int32_t *pcm_data;
    if (real_readi == NULL) return -ENOSYS;
    received = real_readi(pcm, buffer, frames);
    if (received <= 0 || buffer == NULL || control == NULL ||
        atomic_load_explicit(&matched_pcm, memory_order_acquire) != (uintptr_t)pcm) return received;
    pair = atomic_load_explicit(&control->pair, memory_order_acquire);
    if (pair < 1 || pair > 3 || (uint64_t)received > 1024) return received;
    pcm_data = buffer;
    for (snd_pcm_sframes_t frame = 0; frame < received; ++frame) {
        uint32_t point;
        int32_t triangle, tone;
        size_t left = (size_t)frame * 6 + (size_t)(pair - 1) * 2;
        point = (atomic_fetch_add_explicit(&phase, 42852281u, memory_order_relaxed) + 42852281u) >> 16;
        triangle = point < 32768u ? (int32_t)point * 2 - 32768 : 98304 - (int32_t)point * 2;
        tone = triangle * 512; /* peak 2^24: about -42 dBFS */
        pcm_data[left] = clamp_s32((int64_t)pcm_data[left] + tone);
        pcm_data[left + 1] = clamp_s32((int64_t)pcm_data[left + 1] + tone);
    }
    return received;
}
