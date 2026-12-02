#include "input_probe.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <fcntl.h>
#include <unistd.h>

typedef struct _snd_pcm snd_pcm_t;
struct _snd_pcm_hw_params { int format, access; unsigned channels, rate; };
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;
int snd_pcm_hw_params(snd_pcm_t *, snd_pcm_hw_params_t *);
snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *, void *, snd_pcm_uframes_t);
extern int fake_read_limit;

static int fail(const char *what) { fprintf(stderr, "input-probe-test: %s\n", what); return 1; }

int main(void) {
    const char *name = getenv("PRIME_LINK_PROBE_SHM");
    snd_pcm_t *pcm = (snd_pcm_t *)0x1234;
    snd_pcm_hw_params_t profile = {10, 3, 6, 44100};
    int32_t baseline[6 * 256], observed[6 * 256];
    int fd;
    struct prime_link_probe_control *control;
    if (name == NULL) return fail("missing shm name");
    fd = shm_open(name, O_RDWR, 0);
    if (fd < 0) return fail("control missing");
    control = mmap(NULL, sizeof(*control), PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    close(fd);
    if (control == MAP_FAILED || memcmp(control->magic, "PLP1", 4) != 0) return fail("control invalid");
    fake_read_limit = 256;
    if (snd_pcm_hw_params(pcm, &profile) != 0) return fail("configure");
    if (snd_pcm_readi(pcm, baseline, 256) != 256) return fail("baseline read");
    for (unsigned pair = 1; pair <= 3; ++pair) {
        atomic_store(&control->pair, pair);
        if (snd_pcm_readi(pcm, observed, 256) != 256) return fail("probe read");
        unsigned changed = 0;
        for (unsigned frame = 0; frame < 256; ++frame) {
            for (unsigned channel = 0; channel < 6; ++channel) {
                unsigned index = frame * 6 + channel;
                if (observed[index] != baseline[index]) {
                    if (channel / 2 + 1 != pair) return fail("wrong channel changed");
                    if (observed[index] - baseline[index] > (1 << 24) ||
                        observed[index] - baseline[index] < -(1 << 24)) return fail("tone too loud");
                    changed++;
                }
            }
        }
        if (changed < 400) return fail("tone missing");
    }
    atomic_store(&control->pair, 0);
    if (snd_pcm_readi(pcm, observed, 256) != 256 || memcmp(observed, baseline, sizeof baseline) != 0)
        return fail("probe off changed audio");
    profile.channels = 8;
    atomic_store(&control->pair, 1);
    if (snd_pcm_hw_params(pcm, &profile) != 0 || snd_pcm_readi(pcm, observed, 256) != 256 ||
        memcmp(observed, baseline, sizeof baseline) != 0) return fail("mismatched format changed audio");
    munmap(control, sizeof(*control));
    puts("input-probe-test: ok");
    return 0;
}
