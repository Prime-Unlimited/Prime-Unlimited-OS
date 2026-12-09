#define _GNU_SOURCE
#include "deck_render_observer.h"
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <link.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/random.h>
#include <sys/stat.h>
#include <unistd.h>

/* JP24 Engine SHA-256 63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed.
 * This prototype reads bounded output samples after rendering; it never changes PCM. */
#define RENDER_VTABLE_ENTRY 0x2cc7c78u
#define RENDER_FUNCTION 0xf09070u
#define MIXER_VTABLE_ENTRY 0x2cb3798u
#define MIXER_FUNCTION 0x17e1ce0u
#define LINE_IN_VTABLE_ENTRY 0x2cb3288u
#define NEW_MIXER_VTABLE_ENTRY 0x2e19c30u
#define NEW_MIXER_FUNCTION 0x18e1040u
#define NEW_LINE_IN_VTABLE_ENTRY 0x2e19720u

typedef uintptr_t (*render_fn)(void *, uintptr_t, void *, uint32_t, void *,
                               uint32_t, void *, void *);

static render_fn original;
static void **patched_entry;
static struct observer_record *record;
static int inspect_mixer_sources;
static int capture_mixer_pcm;

static void capture_pcm(struct observer_record *r, unsigned instance, uint64_t call,
                        void *buffers, uint32_t channels, uint32_t frames) {
    if (instance >= PRIME_LINK_PCM_CHANNELS || channels != 2 ||
        frames != PRIME_LINK_PCM_FRAMES || buffers == NULL || call == 0) return;
    const float *const *source = buffers;
    if (source[0] == NULL || source[1] == NULL) return;
    struct observer_pcm_block *slot = &r->pcm[instance][call % PRIME_LINK_PCM_BLOCKS];
    uint64_t expected = 0;
    if (!atomic_compare_exchange_strong_explicit(&slot->stamp, &expected, call * 2 - 1,
                                                  memory_order_acq_rel,
                                                  memory_order_relaxed)) {
        /* Existing slots may be reused only after their completed even stamp. */
        if (expected & 1u || !atomic_compare_exchange_strong_explicit(
                &slot->stamp, &expected, call * 2 - 1,
                memory_order_acq_rel, memory_order_relaxed)) return;
    }
    slot->call = call;
    slot->frames = frames;
    memcpy(slot->left, source[0], frames * sizeof(float));
    memcpy(slot->right, source[1], frames * sizeof(float));
    atomic_store_explicit(&slot->stamp, call * 2, memory_order_release);
}

int prime_link_observer_pcm_copy(const struct observer_record *r,
                                 unsigned instance, uint64_t call,
                                 struct observer_pcm_copy *output) {
    if (r == NULL || output == NULL || instance >= PRIME_LINK_PCM_CHANNELS || call == 0)
        return 0;
    const struct observer_pcm_block *slot = &r->pcm[instance][call % PRIME_LINK_PCM_BLOCKS];
    uint64_t before = atomic_load_explicit(&slot->stamp, memory_order_acquire);
    if (before != call * 2) return 0;
    output->call = slot->call;
    output->frames = slot->frames;
    if (output->call != call || output->frames != PRIME_LINK_PCM_FRAMES) return 0;
    memcpy(output->left, slot->left, sizeof(output->left));
    memcpy(output->right, slot->right, sizeof(output->right));
    atomic_thread_fence(memory_order_acquire);
    return atomic_load_explicit(&slot->stamp, memory_order_acquire) == before;
}

/* JP24 MixerChannel::audio traverses a vector of 16-byte source records at
 * self+0xa0 or self+0xb8. The hash contains only source types, not pointers. */
static void observe_source(void *self, struct observer_record *r, unsigned slot) {
    const unsigned char *object = self;
    unsigned active = (*(const unsigned char *)(object + 0xd0)) & 1u;
    const uintptr_t *vector = (const uintptr_t *)(object + (active ? 0xb8 : 0xa0));
    uintptr_t begin = vector[0], end = vector[1];
    if (begin == 0 || end < begin || end - begin > 16u * 64u ||
        (end - begin) % 16u != 0) return;
    atomic_store_explicit(&r->source_count[slot], (uint32_t)((end - begin) / 16u),
                          memory_order_relaxed);
    uint64_t hash = UINT64_C(14695981039346656037);
    uint32_t count = (uint32_t)((end - begin) / 16u);
    for (uint32_t i = 0; i < count; ++i) {
        uintptr_t source = *(const uintptr_t *)(begin + (uintptr_t)i * 16u);
        uintptr_t vtable = source ? *(const uintptr_t *)source : 0;
        if (i == 0)
            atomic_store_explicit(&r->source_vtable[slot], vtable,
                                  memory_order_relaxed);
        hash ^= (uint64_t)vtable;
        hash *= UINT64_C(1099511628211);
    }
    atomic_store_explicit(&r->source_type_hash[slot], hash, memory_order_relaxed);
}

static uint32_t peak_ppm(void *buffers, uint32_t channels, uint32_t frames) {
    if (buffers == NULL || channels != 2 || frames == 0 || frames > 1024) return 0;
    float *const *output = buffers;
    if (output[0] == NULL || output[1] == NULL) return 0;
    float peak = 0;
    for (uint32_t c = 0; c < 2; ++c) {
        for (uint32_t i = 0; i < frames; ++i) {
            float value = output[c][i];
            if (value < 0) value = -value;
            if (value > peak) peak = value;
        }
    }
    if (!(peak >= 0)) return 0; /* NaN */
    if (peak >= 1) return 1000000;
    return (uint32_t)(peak * 1000000.0f);
}

static uintptr_t observe_render(void *self, uintptr_t a1, void *a2, uint32_t channels,
                                void *buffers, uint32_t frames, void *a6, void *a7) {
    uintptr_t result = original(self, a1, a2, channels, buffers, frames, a6, a7);
    struct observer_record *r = record;
    if (r != NULL) {
        atomic_fetch_add_explicit(&r->calls, 1, memory_order_relaxed);
        atomic_store_explicit(&r->last_channels, channels, memory_order_relaxed);
        atomic_store_explicit(&r->last_frames, frames, memory_order_relaxed);
        for (unsigned i = 0; i < 16; ++i) {
            uint64_t expected = 0;
            uint64_t identity = (uint64_t)(uintptr_t)self;
            if (atomic_load_explicit(&r->instances[i], memory_order_relaxed) == identity ||
                atomic_compare_exchange_strong_explicit(&r->instances[i], &expected, identity,
                                                        memory_order_relaxed, memory_order_relaxed)) {
                uint64_t call = atomic_fetch_add_explicit(&r->instance_calls[i], 1,
                                                          memory_order_relaxed) + 1;
                atomic_store_explicit(&r->peak_ppm[i], peak_ppm(buffers, channels, frames),
                                      memory_order_relaxed);
                if (inspect_mixer_sources && (call == 1 || (call & 255u) == 0))
                    observe_source(self, r, i);
                if (capture_mixer_pcm) capture_pcm(r, i, call, buffers, channels, frames);
                break;
            }
        }
    }
    return result;
}

/* Install only while the host is starting. The page is returned to read-only
 * immediately; no caller-visible audio buffer or return value is modified. */
static int install(void **entry, render_fn expected) {
    long page_size = sysconf(_SC_PAGESIZE);
    if (page_size <= 0 || entry == NULL || expected == NULL || *entry != (void *)expected)
        return -1;
    uintptr_t page = (uintptr_t)entry & ~((uintptr_t)page_size - 1);
    if (mprotect((void *)page, (size_t)page_size, PROT_READ | PROT_WRITE) != 0)
        return -1;
    original = expected;
    patched_entry = entry;
    atomic_thread_fence(memory_order_release);
    *entry = (void *)observe_render;
    if (mprotect((void *)page, (size_t)page_size, PROT_READ) != 0) {
        /* Leaving a writable vtable would be unsafe. Terminate before host use. */
        _exit(126);
    }
    return 0;
}

/* The offline harness supplies a synthetic, read-only virtual table. */
int prime_link_observer_test_install(void **entry, void *expected,
                                     struct observer_record *output) {
    if (getenv("PRIME_LINK_OBSERVER_TEST") == NULL || output == NULL) return -1;
    record = output;
    inspect_mixer_sources = getenv("PRIME_LINK_OBSERVER_TEST_MIXER") != NULL;
    capture_mixer_pcm = getenv("PRIME_LINK_OBSERVER_TEST_PCM") != NULL;
    return install(entry, (render_fn)expected);
}

static int main_binary(struct dl_phdr_info *info, size_t size, void *data) {
    (void)size;
    if (info->dlpi_name[0] != '\0') return 0;
    *(uintptr_t *)data = info->dlpi_addr;
    return 1;
}

static int valid_engine_fd(int fd, int mixer_channel) {
    static const unsigned char build_id[20] = {
        0x04, 0x03, 0x35, 0x91, 0x8d, 0xb1, 0x14, 0x4f, 0x0c, 0x34,
        0x52, 0xd6, 0xf2, 0x30, 0x88, 0xd3, 0xc3, 0xa9, 0x46, 0x13
    };
    unsigned char actual[20];
    uint32_t words[8];
    struct stat status;
    if (fd < 0) return 0;
    int stat_ok = fstat(fd, &status) == 0;
    int valid = stat_ok && status.st_size == 49089864 &&
                pread(fd, actual, sizeof(actual), 0x2e0) == (ssize_t)sizeof(actual) &&
                memcmp(actual, build_id, sizeof(actual)) == 0 &&
                pread(fd, &words[0], sizeof(uint32_t),
                      mixer_channel ? MIXER_FUNCTION : RENDER_FUNCTION) == sizeof(uint32_t) &&
                pread(fd, &words[1], sizeof(uint32_t),
                      mixer_channel ? 0x17e1d08 : 0xf0908c) == sizeof(uint32_t) &&
                pread(fd, &words[2], sizeof(uint32_t), 0xd67b5c) == sizeof(uint32_t) &&
                (!mixer_channel ||
                 pread(fd, &words[3], sizeof(uint32_t), 0x17e1030) == sizeof(uint32_t)) &&
                (!mixer_channel ||
                 (pread(fd, &words[4], sizeof(uint32_t), 0x17e1d5c) == sizeof(uint32_t) &&
                  pread(fd, &words[5], sizeof(uint32_t), 0x17e1d60) == sizeof(uint32_t) &&
                  pread(fd, &words[6], sizeof(uint32_t), 0x17e1d78) == sizeof(uint32_t) &&
                  pread(fd, &words[7], sizeof(uint32_t), 0x17e1dd0) == sizeof(uint32_t))) &&
                words[0] == 0xd503233f &&
                words[1] == (mixer_channel ? 0xaa0403f8u : 0xaa0003f4u) &&
                words[2] == 0xf9401048 &&
                (!mixer_channel ||
                 (words[3] == 0x1f010040u && words[4] == 0x910282a1u &&
                  words[5] == 0x9102e2a0u && words[6] == 0x9a811000u &&
                  words[7] == 0xf9400274u));
    if (valid) return 1;
    if (!mixer_channel || !stat_ok || status.st_size != 50607944) return 0;
    static const unsigned char new_build_id[20] = {
        0xaa, 0x7f, 0x6c, 0xc4, 0xb0, 0x63, 0x96, 0xd6, 0x9a, 0x49,
        0x8e, 0x5e, 0x02, 0x28, 0x64, 0x9a, 0xd5, 0x8f, 0x97, 0x29
    };
    static const off_t places[] = {
        NEW_MIXER_FUNCTION, 0x18e1068, 0x18e10bc, 0x18e10c0,
        0x18e10d8, 0x18e1130, 0x18e118c
    };
    static const uint32_t expected[] = {
        0xd503233f, 0xaa0403f8, 0x910282a1, 0x9102e2a0,
        0x9a811000, 0xf9400274, 0xf9402841
    };
    if (pread(fd, actual, sizeof(actual), 0x2e0) != (ssize_t)sizeof(actual) ||
        memcmp(actual, new_build_id, sizeof(actual)) != 0) return 0;
    for (unsigned i = 0; i < sizeof(places) / sizeof(places[0]); ++i) {
        uint32_t word;
        if (pread(fd, &word, sizeof(word), places[i]) != sizeof(word) ||
            word != expected[i]) return 0;
    }
    return 2;
}

static int valid_engine_file(int mixer_channel) {
    int fd = open("/proc/self/exe", O_RDONLY | O_CLOEXEC);
    int build = valid_engine_fd(fd, mixer_channel);
    if (fd >= 0) close(fd);
    return build;
}

int prime_link_observer_test_engine_file(const char *path, int mixer_channel) {
    if (path == NULL) return 0;
    int fd = open(path, O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    int build = valid_engine_fd(fd, mixer_channel);
    if (fd >= 0) close(fd);
    return build;
}

__attribute__((constructor)) static void observer_init(void) {
    char exe[256];
    ssize_t length = readlink("/proc/self/exe", exe, sizeof(exe) - 1);
    if (length <= 0 || length >= (ssize_t)sizeof(exe)) return;
    exe[length] = '\0';
    const char *target = getenv("PRIME_LINK_OBSERVER_TARGET");
    int mixer_channel = target != NULL && strcmp(target, "mixer-channel") == 0;
    inspect_mixer_sources = mixer_channel;
    capture_mixer_pcm = mixer_channel &&
                        getenv("PRIME_LINK_OBSERVER_PCM_CAPTURE") != NULL;
    if (target != NULL && !mixer_channel && strcmp(target, "track-deck") != 0) return;
    if (strcmp(exe, "/usr/Engine/Engine") != 0) return;
    int build = valid_engine_file(mixer_channel);
    if (build == 0) return;
    const char *name = getenv("PRIME_LINK_DECK_SHM");
    if (name == NULL || strncmp(name, "/prime-link-deck-", 17) != 0 ||
        strchr(name + 1, '/') != NULL || strlen(name) > 80) return;
    int fd = shm_open(name, O_CREAT | O_EXCL | O_RDWR | O_CLOEXEC, 0600);
    if (fd < 0) return;
    if (ftruncate(fd, sizeof(struct observer_record)) != 0) {
        close(fd); shm_unlink(name); return;
    }
    void *mapping = mmap(NULL, sizeof(struct observer_record), PROT_READ | PROT_WRITE,
                         MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) { shm_unlink(name); return; }
    record = mapping;
    memset(record, 0, sizeof(*record));
    memcpy(record->magic, "PLD1", 4);
    record->version = 5;
    if (getrandom(&record->engine_generation, sizeof(record->engine_generation),
                  GRND_NONBLOCK) !=
            (ssize_t)sizeof(record->engine_generation) ||
        record->engine_generation == 0) {
        munmap(mapping, sizeof(struct observer_record));
        record = NULL;
        shm_unlink(name);
        return;
    }
    uintptr_t base = 0;
    dl_iterate_phdr(main_binary, &base);
    void **entry = (void **)(base + (mixer_channel ?
        (build == 2 ? NEW_MIXER_VTABLE_ENTRY : MIXER_VTABLE_ENTRY) : RENDER_VTABLE_ENTRY));
    render_fn expected = (render_fn)(base + (mixer_channel ?
        (build == 2 ? NEW_MIXER_FUNCTION : MIXER_FUNCTION) : RENDER_FUNCTION));
    if (mixer_channel &&
        *(void **)(base + (build == 2 ? NEW_LINE_IN_VTABLE_ENTRY : LINE_IN_VTABLE_ENTRY)) !=
            (void *)expected) {
        munmap(mapping, sizeof(struct observer_record));
        record = NULL;
        shm_unlink(name);
        return;
    }
    if (install(entry, expected) != 0) {
        munmap(mapping, sizeof(struct observer_record));
        record = NULL;
        shm_unlink(name);
    }
}

__attribute__((destructor)) static void observer_fini(void) {
    if (patched_entry == NULL) return;
    long page_size = sysconf(_SC_PAGESIZE);
    if (page_size <= 0) return;
    uintptr_t page = (uintptr_t)patched_entry & ~((uintptr_t)page_size - 1);
    if (mprotect((void *)page, (size_t)page_size, PROT_READ | PROT_WRITE) != 0) return;
    *patched_entry = (void *)original;
    (void)mprotect((void *)page, (size_t)page_size, PROT_READ);
}
