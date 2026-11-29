#define _GNU_SOURCE
#include "prime_rt.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;
snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames);

static int fail(const char *text) {
    fprintf(stderr, "rt-test: %s\n", text);
    return 1;
}

static int write_full(int fd, const void *buf, size_t need) {
    const uint8_t *in = buf;
    while (need > 0) {
        ssize_t put = write(fd, in, need);
        if (put < 0) {
            return -1;
        }
        in += put;
        need -= (size_t)put;
    }
    return 0;
}

static int read_full(int fd, void *buf, size_t need) {
    uint8_t *out = buf;
    while (need > 0) {
        ssize_t got = read(fd, out, need);
        if (got <= 0) {
            return -1;
        }
        out += got;
        need -= (size_t)got;
    }
    return 0;
}

static int connect_sock(const char *path) {
    struct sockaddr_un addr;
    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    memset(&addr, 0, sizeof addr);
    addr.sun_family = AF_UNIX;
    memcpy(addr.sun_path, path, strlen(path) + 1);
    if (fd < 0 || connect(fd, (struct sockaddr *)&addr, sizeof addr) != 0) {
        return -1;
    }
    return fd;
}

static int command(int fd, uint32_t type, const void *body, uint32_t size, uint32_t *reply_type) {
    uint32_t head[2] = {size, type};
    if (write_full(fd, head, sizeof head) != 0 || (size > 0 && write_full(fd, body, size) != 0) ||
        read_full(fd, head, sizeof head) != 0) {
        return -1;
    }
    if (head[0] > 0) {
        uint8_t ignore[4088];
        if (head[0] > sizeof ignore || read_full(fd, ignore, head[0]) != 0) {
            return -1;
        }
    }
    *reply_type = head[1];
    return 0;
}

static uint32_t ring_seq(const char *path) {
    int fd = open(path, O_RDONLY);
    struct prime_rt_header header;
    if (fd < 0 || read(fd, &header, sizeof header) != (ssize_t)sizeof header) {
        if (fd >= 0) {
            close(fd);
        }
        return 0xffffffffu;
    }
    close(fd);
    return header.write_seq;
}

int main(void) {
    const char *sock = getenv("PRIME_RT_SOCK");
    const char *shm = getenv("PRIME_RT_SHM");
    int32_t samples[8 * 4];
    int32_t first[8 * 4];
    uint32_t seq;
    uint32_t after;
    uint32_t reply = 0;
    uint8_t hello[12];
    uint16_t stream = PRIME_RT_STREAM_CAPTURE;
    uint32_t abi = PRIME_RT_ABI_U32;
    int fd;
    unsigned i;
    if (sock == NULL || shm == NULL) {
        return fail("paths");
    }
    memset(samples, 0x22, sizeof samples);
    if (snd_pcm_readi(NULL, samples, 4) != 4) {
        return fail("read");
    }
    for (i = 0; i < 32; i++) {
        if (samples[i] != 0x11111111) {
            return fail("buffer changed");
        }
    }
    memcpy(first, samples, sizeof first);
    if (ring_seq(shm) != 0) {
        return fail("copied without subscriber");
    }
    fd = connect_sock(sock);
    if (fd < 0) {
        return fail("socket");
    }
    memset(hello, 0, sizeof hello);
    memcpy(hello, &abi, 4);
    memcpy(hello + 4, "broker", 6);
    if (command(fd, PRIME_RT_HELLO, hello, sizeof hello, &reply) != 0 || reply != PRIME_RT_HELLO) {
        return fail("hello");
    }
    {
        const char *boot_ok = getenv("PRIME_RT_BOOT_OK");
        char got[8];
        int mark;
        ssize_t n;
        if (boot_ok != NULL && boot_ok[0] != '\0') {
            mark = open(boot_ok, O_RDONLY);
            if (mark < 0) {
                return fail("boot-ok");
            }
            n = read(mark, got, sizeof got);
            close(mark);
            if (n != 3 || memcmp(got, "ok\n", 3) != 0) {
                return fail("boot-ok bytes");
            }
        }
    }
    if (command(fd, PRIME_RT_SUBSCRIBE, &stream, sizeof stream, &reply) != 0 || reply != PRIME_RT_SUBSCRIBE) {
        return fail("subscribe");
    }
    if (snd_pcm_readi(NULL, samples, 4) != 4) {
        return fail("read subscribed");
    }
    for (i = 0; i < 32; i++) {
        if (samples[i] != first[i]) {
            return fail("engine buffer mutated");
        }
    }
    seq = ring_seq(shm);
    if (seq != 4) {
        fprintf(stderr, "rt-test: seq %u\n", seq);
        return 1;
    }
    if (command(fd, PRIME_RT_UNSUBSCRIBE, &stream, sizeof stream, &reply) != 0) {
        return fail("unsubscribe");
    }
    if (snd_pcm_readi(NULL, samples, 4) != 4) {
        return fail("read after unsubscribe");
    }
    after = ring_seq(shm);
    if (after != seq) {
        return fail("copied after unsubscribe");
    }
    {
        uint32_t (*abi_fn)(void) = dlsym(RTLD_DEFAULT, "prime_rt_abi");
        uint32_t (*count_fn)(void) = dlsym(RTLD_DEFAULT, "prime_rt_subscriber_count");
        if (abi_fn == NULL || count_fn == NULL || abi_fn() != PRIME_RT_ABI_U32 || count_fn() != 0) {
            return fail("abi");
        }
    }
    close(fd);
    printf("rt-test: ok\n");
    return 0;
}
