#include <stdint.h>

typedef struct _snd_pcm snd_pcm_t;
struct _snd_pcm_hw_params { int format, access; unsigned channels, rate; };
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;

int fake_read_limit = 0;
int snd_pcm_hw_params(snd_pcm_t *pcm, snd_pcm_hw_params_t *params) {
    (void)pcm; (void)params; return 0;
}
int snd_pcm_hw_params_get_format(const snd_pcm_hw_params_t *p, int *out) { *out = p->format; return 0; }
int snd_pcm_hw_params_get_access(const snd_pcm_hw_params_t *p, int *out) { *out = p->access; return 0; }
int snd_pcm_hw_params_get_channels(const snd_pcm_hw_params_t *p, unsigned *out) { *out = p->channels; return 0; }
int snd_pcm_hw_params_get_rate(const snd_pcm_hw_params_t *p, unsigned *out, int *direction) {
    *out = p->rate; *direction = 0; return 0;
}
snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    (void)pcm;
    if (fake_read_limit < 0) return fake_read_limit;
    snd_pcm_uframes_t count = fake_read_limit > 0 && frames > (snd_pcm_uframes_t)fake_read_limit ?
        (snd_pcm_uframes_t)fake_read_limit : frames;
    int32_t *samples = buffer;
    for (snd_pcm_uframes_t i = 0; i < count * 6; ++i) samples[i] = (int32_t)(1000 + i);
    return (snd_pcm_sframes_t)count;
}
