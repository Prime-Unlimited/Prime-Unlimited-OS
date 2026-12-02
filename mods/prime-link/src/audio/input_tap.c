#define _GNU_SOURCE
#include "input_tap.h"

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
static struct prime_link_input_header *ring;
static uint8_t *samples;
static _Atomic uintptr_t matched_pcm;
static atomic_flag writing = ATOMIC_FLAG_INIT;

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

__attribute__((constructor)) static void tap_init(void) {
    const char *name;
    size_t bytes;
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
    name = getenv("PRIME_LINK_INPUT_TAP_SHM");
    if (name == NULL || name[0] != '/' || strchr(name + 1, '/') != NULL || strlen(name) > 80) return;
    bytes = sizeof(*ring) + (size_t)PRIME_LINK_INPUT_FRAMES * PRIME_LINK_INPUT_FRAME_BYTES;
    fd = shm_open(name, O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC, 0600);
    if (fd < 0) return;
    if (ftruncate(fd, (off_t)bytes) != 0) { close(fd); shm_unlink(name); return; }
    mapping = mmap(NULL, bytes, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) { shm_unlink(name); return; }
    ring = mapping;
    samples = (uint8_t *)mapping + sizeof(*ring);
    memset(mapping, 0, bytes);
    memcpy(ring->magic, PRIME_LINK_INPUT_MAGIC, 4);
    ring->abi = 1;
    ring->channels = PRIME_LINK_INPUT_CHANNELS;
    ring->rate = PRIME_LINK_INPUT_RATE;
    ring->frame_bytes = PRIME_LINK_INPUT_FRAME_BYTES;
    ring->capacity = PRIME_LINK_INPUT_FRAMES;
}

int snd_pcm_hw_params(snd_pcm_t *pcm, snd_pcm_hw_params_t *params) {
    int result;
    int format = -1, access = -1, direction = 0;
    unsigned channels = 0, rate = 0;
    if (real_hw_params == NULL) return -ENOSYS;
    result = real_hw_params(pcm, params);
    if (result < 0 || ring == NULL || pcm == NULL || params == NULL) return result;
    if (get_format(params, &format) == 0 && get_access(params, &access) == 0 &&
        get_channels(params, &channels) == 0 && get_rate(params, &rate, &direction) == 0 &&
        format == 10 && access == 3 && channels == PRIME_LINK_INPUT_CHANNELS &&
        rate == PRIME_LINK_INPUT_RATE) {
        atomic_store_explicit(&matched_pcm, (uintptr_t)pcm, memory_order_release);
    } else if (atomic_load_explicit(&matched_pcm, memory_order_acquire) == (uintptr_t)pcm) {
        atomic_store_explicit(&matched_pcm, 0, memory_order_release);
    }
    return result;
}

snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    snd_pcm_sframes_t read_frames;
    uint64_t seq;
    uint32_t count, offset, first;
    if (real_readi == NULL) return -ENOSYS;
    read_frames = real_readi(pcm, buffer, frames);
    if (ring == NULL || read_frames <= 0 || buffer == NULL ||
        atomic_load_explicit(&matched_pcm, memory_order_acquire) != (uintptr_t)pcm) return read_frames;
    if (atomic_flag_test_and_set_explicit(&writing, memory_order_acquire)) {
        atomic_fetch_add_explicit(&ring->drops, 1, memory_order_relaxed);
        return read_frames;
    }
    if ((uint64_t)read_frames > PRIME_LINK_INPUT_FRAMES) {
        atomic_fetch_add_explicit(&ring->drops, 1, memory_order_relaxed);
        atomic_flag_clear_explicit(&writing, memory_order_release);
        return read_frames;
    }
    count = (uint32_t)read_frames;
    atomic_fetch_add_explicit(&ring->write_guard, 1, memory_order_acq_rel);
    seq = atomic_load_explicit(&ring->write_seq, memory_order_relaxed);
    offset = (uint32_t)(seq & (PRIME_LINK_INPUT_FRAMES - 1u));
    first = PRIME_LINK_INPUT_FRAMES - offset;
    if (count <= first) {
        memcpy(samples + (size_t)offset * PRIME_LINK_INPUT_FRAME_BYTES, buffer,
               (size_t)count * PRIME_LINK_INPUT_FRAME_BYTES);
    } else {
        memcpy(samples + (size_t)offset * PRIME_LINK_INPUT_FRAME_BYTES, buffer,
               (size_t)first * PRIME_LINK_INPUT_FRAME_BYTES);
        memcpy(samples, (const uint8_t *)buffer + (size_t)first * PRIME_LINK_INPUT_FRAME_BYTES,
               (size_t)(count - first) * PRIME_LINK_INPUT_FRAME_BYTES);
    }
    atomic_store_explicit(&ring->write_seq, seq + count, memory_order_release);
    atomic_fetch_add_explicit(&ring->write_guard, 1, memory_order_release);
    atomic_flag_clear_explicit(&writing, memory_order_release);
    return read_frames;
}
