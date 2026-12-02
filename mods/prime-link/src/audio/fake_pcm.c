#include <stdint.h>

typedef struct _snd_pcm snd_pcm_t;
struct _snd_pcm_hw_params { int format, access; unsigned channels, rate; };
typedef struct _snd_pcm_hw_params snd_pcm_hw_params_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;

int fake_write_limit = 0;
int snd_pcm_hw_params(snd_pcm_t *pcm, snd_pcm_hw_params_t *params) {
    (void)pcm; (void)params; return 0;
}
int snd_pcm_hw_params_get_format(const snd_pcm_hw_params_t *p, int *out) { *out = p->format; return 0; }
int snd_pcm_hw_params_get_access(const snd_pcm_hw_params_t *p, int *out) { *out = p->access; return 0; }
int snd_pcm_hw_params_get_channels(const snd_pcm_hw_params_t *p, unsigned *out) { *out = p->channels; return 0; }
int snd_pcm_hw_params_get_rate(const snd_pcm_hw_params_t *p, unsigned *out, int *direction) {
    *out = p->rate; *direction = 0; return 0;
}
snd_pcm_sframes_t snd_pcm_writei(snd_pcm_t *pcm, const void *buffer, snd_pcm_uframes_t frames) {
    (void)pcm; (void)buffer;
    if (fake_write_limit < 0) return fake_write_limit;
    return fake_write_limit > 0 && frames > (snd_pcm_uframes_t)fake_write_limit ? fake_write_limit : (snd_pcm_sframes_t)frames;
}
