#include "output_tap.h"

#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
struct _snd_pcm_hw_params { int format, access; unsigned channels, rate; };
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;
int snd_pcm_hw_params(snd_pcm_t *, snd_pcm_hw_params_t *);
snd_pcm_sframes_t snd_pcm_writei(snd_pcm_t *, const void *, snd_pcm_uframes_t);
extern int fake_write_limit;

static int fail(const char *what) { fprintf(stderr, "output-tap-test: %s\n", what); return 1; }

int main(void) {
    const char *name = getenv("PRIME_LINK_TAP_SHM");
    snd_pcm_t *pcm = (snd_pcm_t *)0x1234;
    snd_pcm_hw_params_t profile = {10, 3, 8, 44100};
    int32_t data[8 * 4];
    int32_t original[8 * 4];
    int fd;
    void *mapping;
    struct prime_link_output_header *header;
    int32_t *captured;
    size_t bytes = sizeof(*header) + (size_t)PRIME_LINK_OUTPUT_FRAMES * PRIME_LINK_OUTPUT_FRAME_BYTES;
    unsigned i;
    if (name == NULL) return fail("missing shm name");
    for (i = 0; i < 32; ++i) data[i] = (int32_t)(1000 + i);
    memcpy(original, data, sizeof data);
    if (snd_pcm_writei(pcm, data, 4) != 4) return fail("unconfigured pass-through");
    fd = shm_open(name, O_RDONLY, 0);
    if (fd < 0) return fail("ring missing");
    mapping = mmap(NULL, bytes, PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) return fail("ring map");
    header = mapping;
    captured = (int32_t *)((unsigned char *)mapping + sizeof(*header));
    if (memcmp(header->magic, PRIME_LINK_OUTPUT_MAGIC, 4) != 0 || header->channels != 8 ||
        header->rate != 44100 || atomic_load(&header->write_seq) != 0) return fail("initial header");
    if (snd_pcm_hw_params(pcm, &profile) != 0) return fail("configure");
    fake_write_limit = 2;
    if (snd_pcm_writei(pcm, data, 4) != 2) return fail("partial write result");
    if (atomic_load(&header->write_seq) != 2 || memcmp(captured, data, 2 * 8 * sizeof(int32_t)) != 0)
        return fail("partial capture");
    if (atomic_load(&header->write_guard) != 2) return fail("unstable write guard");
    if (memcmp(data, original, sizeof data) != 0) return fail("Engine buffer changed");
    fake_write_limit = -32;
    if (snd_pcm_writei(pcm, data, 4) != -32 || atomic_load(&header->write_seq) != 2)
        return fail("failed write copied");
    fake_write_limit = 2;
    profile.channels = 6;
    if (snd_pcm_hw_params(pcm, &profile) != 0 || snd_pcm_writei(pcm, data, 4) != 2 ||
        atomic_load(&header->write_seq) != 2) return fail("mismatched format copied");
    munmap(mapping, bytes);
    puts("output-tap-test: ok");
    return 0;
}
