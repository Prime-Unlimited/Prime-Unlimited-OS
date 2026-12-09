#ifndef PRIME_LINK_DECK_RENDER_OBSERVER_H
#define PRIME_LINK_DECK_RENDER_OBSERVER_H

#include <stdatomic.h>
#include <stdint.h>

#define PRIME_LINK_PCM_CHANNELS 4u
#define PRIME_LINK_PCM_BLOCKS 64u
#define PRIME_LINK_PCM_FRAMES 256u

struct observer_pcm_block {
    _Atomic uint64_t stamp;
    uint64_t call;
    uint32_t frames;
    float left[PRIME_LINK_PCM_FRAMES];
    float right[PRIME_LINK_PCM_FRAMES];
};

struct observer_pcm_copy {
    uint64_t call;
    uint32_t frames;
    float left[PRIME_LINK_PCM_FRAMES];
    float right[PRIME_LINK_PCM_FRAMES];
};

struct observer_record {
    char magic[4];
    uint32_t version;
    uint64_t engine_generation;
    _Atomic uint64_t calls;
    _Atomic uint64_t instances[16];
    _Atomic uint64_t instance_calls[16];
    _Atomic uint32_t peak_ppm[16];
    _Atomic uint32_t last_channels;
    _Atomic uint32_t last_frames;
    uint8_t reserved[40];
    _Atomic uint64_t source_vtable[16];
    _Atomic uint32_t source_count[16];
    _Atomic uint64_t source_type_hash[16];
    struct observer_pcm_block pcm[PRIME_LINK_PCM_CHANNELS][PRIME_LINK_PCM_BLOCKS];
};

int prime_link_observer_test_install(void **entry, void *expected,
                                     struct observer_record *output);
/* Returns 1 for the original guarded Engine, 2 for the newer mixer-only
 * layout, and 0 for an unsupported or mismatched file. No hook is installed. */
int prime_link_observer_test_engine_file(const char *path, int mixer_channel);
int prime_link_observer_pcm_copy(const struct observer_record *record,
                                 unsigned instance, uint64_t call,
                                 struct observer_pcm_copy *output);

#endif
