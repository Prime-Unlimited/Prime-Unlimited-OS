#include "input_tap.h"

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
snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *, void *, snd_pcm_uframes_t);
extern int fake_read_limit;

static int fail(const char *what) { fprintf(stderr, "input-tap-test: %s\n", what); return 1; }

int main(void) {
    const char *name = getenv("PRIME_LINK_INPUT_TAP_SHM");
    snd_pcm_t *pcm = (snd_pcm_t *)0x1234;
    snd_pcm_hw_params_t profile = {10, 3, 6, 44100};
    int32_t data[6 * 4];
    int fd;
    void *mapping;
    struct prime_link_input_header *header;
    int32_t *captured;
    size_t bytes = sizeof(*header) + (size_t)PRIME_LINK_INPUT_FRAMES * PRIME_LINK_INPUT_FRAME_BYTES;
    if (name == NULL) return fail("missing shm name");
    fd = shm_open(name, O_RDONLY, 0);
    if (fd < 0) return fail("ring missing");
    mapping = mmap(NULL, bytes, PROT_READ, MAP_SHARED, fd, 0);
    close(fd);
    if (mapping == MAP_FAILED) return fail("ring map");
    header = mapping;
    captured = (int32_t *)((unsigned char *)mapping + sizeof(*header));
    if (memcmp(header->magic, PRIME_LINK_INPUT_MAGIC, 4) != 0 || header->channels != 6 ||
        header->rate != 44100 || atomic_load(&header->write_seq) != 0) return fail("initial header");
    if (snd_pcm_hw_params(pcm, &profile) != 0) return fail("configure");
    fake_read_limit = 2;
    if (snd_pcm_readi(pcm, data, 4) != 2) return fail("partial read result");
    if (atomic_load(&header->write_seq) != 2 || memcmp(captured, data, 2 * 6 * sizeof(int32_t)) != 0)
        return fail("partial capture");
    if (atomic_load(&header->write_guard) != 2) return fail("unstable write guard");
    fake_read_limit = -32;
    if (snd_pcm_readi(pcm, data, 4) != -32 || atomic_load(&header->write_seq) != 2)
        return fail("failed read copied");
    fake_read_limit = 2;
    profile.channels = 8;
    if (snd_pcm_hw_params(pcm, &profile) != 0 || snd_pcm_readi(pcm, data, 4) != 2 ||
        atomic_load(&header->write_seq) != 2) return fail("mismatched format copied");
    munmap(mapping, bytes);
    puts("input-tap-test: ok");
    return 0;
}
