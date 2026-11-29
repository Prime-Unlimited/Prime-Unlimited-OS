typedef struct _snd_pcm snd_pcm_t;
typedef long snd_pcm_sframes_t;
typedef unsigned long snd_pcm_uframes_t;

snd_pcm_sframes_t snd_pcm_readi(snd_pcm_t *pcm, void *buffer, snd_pcm_uframes_t frames) {
    unsigned long i;
    int *samples = buffer;
    (void)pcm;
    for (i = 0; i < frames * 8u; i++) {
        samples[i] = 0x11111111;
    }
    return (snd_pcm_sframes_t)frames;
}

snd_pcm_sframes_t snd_pcm_writei(snd_pcm_t *pcm, const void *buffer, snd_pcm_uframes_t frames) {
    (void)pcm;
    (void)buffer;
    return (snd_pcm_sframes_t)frames;
}
