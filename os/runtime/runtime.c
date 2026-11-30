#define _GNU_SOURCE
#include "prime_rt.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;
typedef snd_pcm_sframes_t (*pcm_rw_fn)(snd_pcm_t *, void *, snd_pcm_uframes_t);

enum { FORMAT_UNKNOWN = 0, FORMAT_OK = 1, FORMAT_BAD = 2 };
enum { SND_PCM_ACCESS_RW_INTERLEAVED = 3, SND_PCM_FORMAT_S32_LE = 10 };

static struct prime_rt_header *header;
static uint8_t *payload;
static size_t payload_bytes;
static int passthrough = 1;
static _Atomic int format_state = FORMAT_UNKNOWN;
static _Atomic uintptr_t real_readi_bits;
static _Atomic uintptr_t real_writei_bits;
static _Atomic uintptr_t seen_pcm_bits;
static pthread_t control_thread;
static int control_started;
static int listen_fd = -1;

static pcm_rw_fn load_sym(const char *name, _Atomic uintptr_t *slot) {
    uintptr_t bits = atomic_load_explicit(slot, memory_order_acquire);
    if (bits != 0) {
        return (pcm_rw_fn)bits;
    }
    pcm_rw_fn fn = (pcm_rw_fn)dlsym(RTLD_NEXT, name);
    if (fn != NULL) {
        atomic_store_explicit(slot, (uintptr_t)fn, memory_order_release);
    }
    return fn;
}

static void mark_boot_ok(void) {
    static int done;
    const char *path;
    int fd;
    if (done) {
        return;
    }
    done = 1;
    path = getenv("PRIME_RT_BOOT_OK");
    if (path == NULL || path[0] == '\0') {
        path = "/data/prime-unlimited/os/boot-ok";
    }
    fd = open(path, O_WRONLY | O_CREAT | O_TRUNC, 0644);
    if (fd < 0) {
        return;
    }
    if (write(fd, "ok\n", 3) < 0) {
    }
    close(fd);
}

static void log_line(const char *text) {
    const char *path = getenv("PRIME_RT_LOG");
    int fd;
    if (path == NULL || path[0] == '\0') {
        path = "/data/prime-unlimited/logs/runtime.log";
    }
    fd = open(path, O_WRONLY | O_CREAT | O_APPEND, 0644);
    if (fd < 0) {
        return;
    }
    if (write(fd, text, strlen(text)) < 0) {
    }
    close(fd);
}

static uint32_t load_u32(_Atomic uint32_t *slot) {
    return atomic_load_explicit(slot, memory_order_acquire);
}

static void store_u32(_Atomic uint32_t *slot, uint32_t value) {
    atomic_store_explicit(slot, value, memory_order_release);
}

static int profile_matches(unsigned channels, unsigned rate, int access, int format) {
    return channels == PRIME_RT_JC11S_CHANNELS && rate == PRIME_RT_RATE &&
           access == SND_PCM_ACCESS_RW_INTERLEAVED && format == SND_PCM_FORMAT_S32_LE;
}

static void remember_format(void) {
    snd_pcm_t *pcm;
    void *params = NULL;
    int (*hw_malloc)(void **);
    int (*hw_current)(snd_pcm_t *, void *);
    int (*hw_format)(const void *, int *);
    int (*hw_access)(const void *, int *);
    int (*hw_channels)(const void *, unsigned *);
    int (*hw_rate)(const void *, unsigned *, int *);
    void (*hw_free)(void *);
    unsigned channels = 0;
    unsigned rate = 0;
    int format = -1;
    int access = -1;
    int ready;
    const char *forced;

    ready = atomic_load_explicit(&format_state, memory_order_acquire);
    if (ready != FORMAT_UNKNOWN) {
        return;
    }
    forced = getenv("PRIME_RT_PROFILE");
    if (forced != NULL && strcmp(forced, "JC11S") == 0) {
        atomic_store_explicit(&format_state, FORMAT_OK, memory_order_release);
        return;
    }
    pcm = (snd_pcm_t *)atomic_load_explicit(&seen_pcm_bits, memory_order_acquire);
    if (pcm == NULL) {
        return;
    }
    hw_malloc = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_malloc");
    hw_current = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_current");
    hw_format = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_get_format");
    hw_access = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_get_access");
    hw_channels = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_get_channels");
    hw_rate = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_get_rate");
    hw_free = dlsym(RTLD_DEFAULT, "snd_pcm_hw_params_free");
    if (hw_malloc == NULL || hw_current == NULL || hw_format == NULL || hw_access == NULL ||
        hw_channels == NULL || hw_rate == NULL || hw_free == NULL || hw_malloc(&params) < 0) {
        return;
    }
    if (hw_current(pcm, params) < 0 || hw_format(params, &format) < 0 || hw_access(params, &access) < 0 ||
        hw_channels(params, &channels) < 0 || hw_rate(params, &rate, NULL) < 0) {
        hw_free(params);
        atomic_store_explicit(&format_state, FORMAT_BAD, memory_order_release);
        store_u32((_Atomic uint32_t *)&header->flags, load_u32((_Atomic uint32_t *)&header->flags) | PRIME_RT_FLAG_FORMAT);
        return;
    }
    hw_free(params);
    if (profile_matches(channels, rate, access, format)) {
        atomic_store_explicit(&format_state, FORMAT_OK, memory_order_release);
        return;
    }
    atomic_store_explicit(&format_state, FORMAT_BAD, memory_order_release);
    store_u32((_Atomic uint32_t *)&header->flags, load_u32((_Atomic uint32_t *)&header->flags) | PRIME_RT_FLAG_FORMAT);
}

static void copy_capture(const void *source, uint32_t frames) {
    uint32_t capacity;
    uint32_t seq;
    uint32_t index;
    uint32_t first;
    uint32_t frame_bytes;
    uint8_t *dest;

    if (passthrough || header == NULL || frames == 0) {
        return;
    }
    if (load_u32((_Atomic uint32_t *)&header->subscribers) == 0) {
        return;
    }
    if (atomic_load_explicit(&format_state, memory_order_acquire) != FORMAT_OK) {
        return;
    }
    capacity = header->capacity;
    frame_bytes = header->frame_bytes;
    if (capacity == 0 || (capacity & (capacity - 1u)) != 0 || frame_bytes == 0 || frames > capacity) {
        atomic_fetch_add_explicit((_Atomic uint32_t *)&header->drops, 1, memory_order_relaxed);
        return;
    }
    seq = load_u32((_Atomic uint32_t *)&header->write_seq);
    index = seq & (capacity - 1u);
    dest = payload + (size_t)index * frame_bytes;
    first = capacity - index;
    if (frames <= first) {
        memcpy(dest, source, (size_t)frames * frame_bytes);
    } else {
        memcpy(dest, source, (size_t)first * frame_bytes);
        memcpy(payload, (const uint8_t *)source + (size_t)first * frame_bytes, (size_t)(frames - first) * frame_bytes);
    }
    store_u32((_Atomic uint32_t *)&header->write_seq, seq + frames);
}

static int read_full(int fd, void *buf, size_t need) {
    uint8_t *out = buf;
    while (need > 0) {
        ssize_t got = read(fd, out, need);
        if (got == 0) {
            return -1;
        }
        if (got < 0) {
            if (errno == EINTR) {
                continue;
            }
            return -1;
        }
        out += got;
        need -= (size_t)got;
    }
    return 0;
}

static int write_full(int fd, const void *buf, size_t need) {
    const uint8_t *in = buf;
    while (need > 0) {
        ssize_t put = write(fd, in, need);
        if (put < 0) {
            if (errno == EINTR) {
                continue;
            }
            return -1;
        }
        in += put;
        need -= (size_t)put;
    }
    return 0;
}

static void reply(int fd, uint32_t type, const void *body, uint32_t size) {
    uint32_t head[2];
    head[0] = size;
    head[1] = type;
    if (write_full(fd, head, sizeof head) == 0 && size > 0) {
        write_full(fd, body, size);
    }
}

static void fill_stats(struct prime_rt_stats *stats) {
    memset(stats, 0, sizeof *stats);
    stats->abi = PRIME_RT_ABI_U32;
    if (header == NULL) {
        stats->flags = PRIME_RT_FLAG_PASSTHROUGH;
        return;
    }
    stats->write_seq = load_u32((_Atomic uint32_t *)&header->write_seq);
    stats->drops = load_u32((_Atomic uint32_t *)&header->drops);
    stats->subscribers = load_u32((_Atomic uint32_t *)&header->subscribers);
    stats->overruns = stats->drops;
    stats->flags = load_u32((_Atomic uint32_t *)&header->flags);
}

static void change_subscribers(int delta) {
    uint32_t value;
    if (header == NULL) {
        return;
    }
    value = load_u32((_Atomic uint32_t *)&header->subscribers);
    if (delta < 0) {
        value = value == 0 ? 0 : value - 1u;
    } else if (value < 1000000u) {
        value += 1u;
    }
    store_u32((_Atomic uint32_t *)&header->subscribers, value);
}

static void handle_client(int fd) {
    for (;;) {
        uint32_t head[2];
        uint8_t body[4088];
        uint16_t stream = 0;
        struct prime_rt_stats stats;
        if (read_full(fd, head, sizeof head) != 0 || head[0] > sizeof body) {
            break;
        }
        if (head[0] > 0 && read_full(fd, body, head[0]) != 0) {
            break;
        }
        remember_format();
        if (head[1] == PRIME_RT_HELLO && head[0] == 12 && memcmp(body + 4, "broker", 6) == 0) {
            mark_boot_ok();
            reply(fd, PRIME_RT_HELLO, body, 4);
            continue;
        }
        if ((head[1] == PRIME_RT_SUBSCRIBE || head[1] == PRIME_RT_UNSUBSCRIBE) && head[0] >= 2) {
            memcpy(&stream, body, 2);
            if (stream == PRIME_RT_STREAM_CAPTURE) {
                change_subscribers(head[1] == PRIME_RT_SUBSCRIBE ? 1 : -1);
            }
            reply(fd, head[1], &stream, 2);
            continue;
        }
        if (head[1] == PRIME_RT_STATS && head[0] == 0) {
            fill_stats(&stats);
            reply(fd, PRIME_RT_STATS, &stats, sizeof stats);
            continue;
        }
        if (head[1] == PRIME_RT_RESET && head[0] == 0) {
            if (header != NULL) {
                store_u32((_Atomic uint32_t *)&header->subscribers, 0);
            }
            reply(fd, PRIME_RT_RESET, NULL, 0);
            continue;
        }
        reply(fd, PRIME_RT_UNKNOWN, NULL, 0);
    }
    if (header != NULL) {
        store_u32((_Atomic uint32_t *)&header->subscribers, 0);
    }
}

static void *control_main(void *unused) {
    (void)unused;
    for (;;) {
        int fd = accept(listen_fd, NULL, NULL);
        if (fd < 0) {
            if (errno == EINTR) {
                continue;
            }
            return NULL;
        }
        handle_client(fd);
        close(fd);
    }
}

static int open_ring(void) {
    int fd;
    struct prime_rt_header fresh;
    size_t bytes;
    void *map;
    fd = shm_open("/prime-runtime-capture", O_RDWR | O_CREAT, 0600);
    if (fd < 0) {
        return -1;
    }
    bytes = PRIME_RT_HEADER_BYTES + (size_t)PRIME_RT_CAPTURE_FRAMES * PRIME_RT_JC11S_CHANNELS * 4u;
    if (ftruncate(fd, (off_t)bytes) != 0) {
        close(fd);
        return -1;
    }
    map = mmap(NULL, bytes, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    close(fd);
    if (map == MAP_FAILED) {
        return -1;
    }
    header = map;
    payload = (uint8_t *)map + PRIME_RT_HEADER_BYTES;
    payload_bytes = bytes - PRIME_RT_HEADER_BYTES;
    if (memcmp(header->magic, PRIME_RT_MAGIC, 4) == 0 && header->abi == 1 &&
        header->capacity == PRIME_RT_CAPTURE_FRAMES && header->frame_bytes == PRIME_RT_JC11S_CHANNELS * 4u) {
        return 0;
    }
    memset(&fresh, 0, sizeof fresh);
    memcpy(fresh.magic, PRIME_RT_MAGIC, 4);
    fresh.abi = 1;
    fresh.channels = PRIME_RT_JC11S_CHANNELS;
    fresh.rate = PRIME_RT_RATE;
    fresh.frame_bytes = PRIME_RT_JC11S_CHANNELS * 4u;
    fresh.capacity = PRIME_RT_CAPTURE_FRAMES;
    memcpy(header, &fresh, sizeof fresh);
    memset(payload, 0, payload_bytes);
    return 0;
}

static int open_socket(void) {
    struct sockaddr_un addr;
    const char *path = getenv("PRIME_RT_SOCK");
    if (path == NULL || path[0] == '\0') {
        mkdir("/run/prime-unlimited", 0750);
        path = "/run/prime-unlimited/runtime.sock";
    }
    memset(&addr, 0, sizeof addr);
    addr.sun_family = AF_UNIX;
    if (strlen(path) >= sizeof addr.sun_path) {
        return -1;
    }
    memcpy(addr.sun_path, path, strlen(path) + 1);
    unlink(path);
    listen_fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (listen_fd < 0 || bind(listen_fd, (struct sockaddr *)&addr, sizeof addr) != 0 ||
        chmod(path, 0660) != 0 || listen(listen_fd, 1) != 0) {
        if (listen_fd >= 0) {
            close(listen_fd);
            listen_fd = -1;
        }
        return -1;
    }
    return 0;
}

static int engine_process(void) {
    char name[16];
    char executable[256];
    int fd;
    ssize_t got;
    const char *test = getenv("PRIME_RT_TEST");
    memset(name, 0, sizeof name);
    fd = open("/proc/self/comm", O_RDONLY);
    if (fd >= 0) {
        got = read(fd, name, sizeof name - 1);
        close(fd);
        if (got > 0 && name[got - 1] == '\n') {
            name[got - 1] = '\0';
        }
    }
    if (strcmp(name, "EMain") == 0 || strcmp(name, "Engine") == 0) {
        memset(executable, 0, sizeof executable);
        got = readlink("/proc/self/exe", executable, sizeof executable - 1);
        if (got > 0 && got < (ssize_t)sizeof executable &&
            strcmp(executable, "/usr/Engine/Engine") == 0) {
            return 1;
        }
    }
    return test != NULL && strcmp(test, "1") == 0 && strcmp(name, "prime-rt-test") == 0;
}

static void prime_rt_init(void) __attribute__((constructor));
static void prime_rt_init(void) {
    load_sym("snd_pcm_readi", &real_readi_bits);
    load_sym("snd_pcm_writei", &real_writei_bits);
    if (!engine_process()) {
        passthrough = 1;
        return;
    }
    if (getenv("PRIME_RT_PROFILE") != NULL && strcmp(getenv("PRIME_RT_PROFILE"), "JC11S") == 0) {
        atomic_store_explicit(&format_state, FORMAT_OK, memory_order_release);
    }
    if (open_ring() != 0 || open_socket() != 0 || pthread_create(&control_thread, NULL, control_main, NULL) != 0) {
        passthrough = 1;
        if (header != NULL) {
            store_u32((_Atomic uint32_t *)&header->flags, PRIME_RT_FLAG_PASSTHROUGH);
        }
        log_line("runtime: passthrough\n");
        mark_boot_ok();
        return;
    }
    passthrough = 0;
    log_line("runtime: ready\n");
}

uint32_t prime_rt_abi(void) { return PRIME_RT_ABI_U32; }

int prime_rt_stats(struct prime_rt_stats *out) {
    if (out == NULL) {
        return -1;
    }
    fill_stats(out);
    return 0;
}

uint32_t prime_rt_subscriber_count(void) {
    if (header == NULL) {
        return 0;
    }
    return load_u32((_Atomic uint32_t *)&header->subscribers);
}

snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    pcm_rw_fn real_read = load_sym("snd_pcm_readi", &real_readi_bits);
    snd_pcm_sframes_t got;
    if (real_read == NULL) {
        return -1;
    }
    got = real_read(pcm, buffer, frames);
    if (pcm != NULL) {
        atomic_store_explicit(&seen_pcm_bits, (uintptr_t)pcm, memory_order_release);
        /* The broker may subscribe before Engine has opened/configured ALSA.
         * Validate lazily from the first real capture read as well, so capture
         * does not depend on a later control-protocol request. */
        remember_format();
    }
    if (got > 0) {
        copy_capture(buffer, (uint32_t)got);
    }
    return got;
}

snd_pcm_sframes_t snd_pcm_writei(snd_pcm_t *pcm, const void *buffer, snd_pcm_uframes_t frames) {
    pcm_rw_fn real_write = load_sym("snd_pcm_writei", &real_writei_bits);
    if (real_write == NULL) {
        return -1;
    }
    return real_write(pcm, (void *)buffer, frames);
}
